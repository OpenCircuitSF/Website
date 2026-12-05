package handlers

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/apitokens"
	"github.com/brennanMKE/OpenCircuitSF/internal/mailing"
)

// campaignStatuses are email_campaigns' status values, in list order.
var campaignStatuses = []string{
	mailing.CampaignStatusDraft,
	mailing.CampaignStatusScheduled,
	mailing.CampaignStatusSending,
	mailing.CampaignStatusPausedDeliveryHealth,
	mailing.CampaignStatusSent,
	mailing.CampaignStatusCanceled,
	mailing.CampaignStatusFailed,
}

// campaignAPIError maps a campaign error to the v1 envelope, from the same
// table the admin routes use (campaignErrInfo). An unrecognised error is
// returned as is, so api.AsError logs it and answers 500.
func campaignAPIError(err error) error {
	if err == nil {
		return nil
	}
	var ae *api.Error
	if errors.As(err, &ae) {
		return err
	}
	status, field, msg := campaignErrInfo(err)
	switch status {
	case http.StatusNotFound:
		return api.NotFound("campaign")
	case http.StatusConflict:
		return api.Conflict(msg)
	case http.StatusBadRequest:
		if field == "" {
			field = "body"
		}
		return api.Validation(map[string]string{field: msg})
	}
	return err
}

// ── shapes ───────────────────────────────────────────────────────────────────

type newsletterCampaignV1 struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Subject      string     `json:"subject"`
	Preheader    *string    `json:"preheader"`
	Status       string     `json:"status" jsonschema:"draft, scheduled, sending, paused_delivery_health, sent, canceled or failed"`
	Editable     bool       `json:"editable" jsonschema:"true only for a draft: update_newsletter_draft refuses anything else"`
	AudienceMode string     `json:"audience_mode"`
	InterestIDs  []int64    `json:"interest_ids"`
	Slug         string     `json:"slug"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	ScheduledAt  *time.Time `json:"scheduled_at"`
	CompletedAt  *time.Time `json:"completed_at"`
	TestSentAt   *time.Time `json:"test_sent_at"`
	AdminURL     string     `json:"admin_url" jsonschema:"where the user reviews, test-sends and sends it in the admin"`
}

type newsletterCampaignDetailV1 struct {
	newsletterCampaignV1
	BodyMD string `json:"body_md"`
}

func (d V1Deps) toNewsletterCampaignV1(c mailing.Campaign) newsletterCampaignV1 {
	ids := c.InterestIDs
	if ids == nil {
		ids = []int64{}
	}
	created, updated := c.CreatedAt, c.UpdatedAt
	return newsletterCampaignV1{
		ID:           c.ID,
		Name:         c.Name,
		Subject:      c.Subject,
		Preheader:    c.Preheader,
		Status:       c.Status,
		Editable:     c.Status == mailing.CampaignStatusDraft,
		AudienceMode: c.AudienceMode,
		InterestIDs:  ids,
		Slug:         c.Slug,
		CreatedAt:    *inPacific(&created),
		UpdatedAt:    *inPacific(&updated),
		ScheduledAt:  inPacific(c.ScheduledAt),
		CompletedAt:  inPacific(c.CompletedAt),
		TestSentAt:   inPacific(c.TestSentAt),
		AdminURL:     strings.TrimRight(d.BaseURL, "/") + "/admin#/campaigns/" + strconv.FormatInt(c.ID, 10),
	}
}

func (d V1Deps) toNewsletterCampaignDetailV1(c mailing.Campaign) newsletterCampaignDetailV1 {
	return newsletterCampaignDetailV1{newsletterCampaignV1: d.toNewsletterCampaignV1(c), BodyMD: c.BodyMD}
}

// ── inputs ───────────────────────────────────────────────────────────────────

type newsletterCampaignIDIn struct {
	ID int64 `json:"id" path:"id"`
}

type listNewsletterCampaignsIn struct {
	api.Page
	Status *string `json:"status,omitempty" query:"status" jsonschema:"draft, scheduled, sending, paused_delivery_health, sent, canceled or failed"`
}

type createNewsletterDraftIn struct {
	Name            string  `json:"name" jsonschema:"internal name, shown only in the admin"`
	Subject         string  `json:"subject"`
	BodyMD          string  `json:"body_md" jsonschema:"Markdown"`
	Preheader       *string `json:"preheader,omitempty"`
	AudienceMode    string  `json:"audience_mode,omitempty" jsonschema:"all, any_of (the default) or all_of; any_of and all_of need interest_ids"`
	InterestIDs     []int64 `json:"interest_ids,omitempty" jsonschema:"ids from list_interests"`
	NewsletterMonth *string `json:"newsletter_month,omitempty" jsonschema:"YYYY-MM; names the archive page by month instead of by subject"`
}

type updateNewsletterDraftIn struct {
	ID           int64    `json:"id" path:"id"`
	Name         *string  `json:"name,omitempty" jsonschema:"internal name, shown only in the admin"`
	Subject      *string  `json:"subject,omitempty"`
	Preheader    *string  `json:"preheader,omitempty" jsonschema:"empty clears it"`
	BodyMD       *string  `json:"body_md,omitempty" jsonschema:"Markdown"`
	AudienceMode *string  `json:"audience_mode,omitempty" jsonschema:"all, any_of or all_of; any_of and all_of need interest_ids"`
	InterestIDs  *[]int64 `json:"interest_ids,omitempty" jsonschema:"replaces the list; ids from list_interests"`
}

type newsletterCampaignCursor struct {
	ID int64 `json:"id"`
}

// newsletterOperations are #0759's four newsletter operations: list, get,
// create a draft, and edit a draft. None sends, schedules, test-sends,
// deletes or changes a campaign's status — that stays in the admin. The
// writes run CampaignDrafts, the same code as POST/PATCH /admin/campaigns.
// Building them never touches d.Campaigns: the closures read it only when
// called, so a parity test may pass V1Deps{}.
func newsletterOperations(d V1Deps) []api.Operation {
	return []api.Operation{
		api.Define(api.Operation{
			Name: "list_newsletter_campaigns", Method: http.MethodGet, Path: "/api/v1/campaigns",
			Scope:       apitokens.ScopeNewsletterRead,
			Summary:     "List newsletter campaigns, newest first: drafts, scheduled and sent, each with the admin link where the user reviews and sends it.",
			Description: "get_newsletter_campaign adds the Markdown body. Times are Pacific.",
		}, func(ctx context.Context, in listNewsletterCampaignsIn) (api.List[newsletterCampaignV1], error) {
			if in.Status != nil && !slices.Contains(campaignStatuses, *in.Status) {
				return api.List[newsletterCampaignV1]{}, api.Validation(map[string]string{
					"status": "must be one of " + strings.Join(campaignStatuses, ", "),
				})
			}
			all, err := d.Campaigns.store.List(ctx)
			if err != nil {
				return api.List[newsletterCampaignV1]{}, err
			}
			items := make([]newsletterCampaignV1, 0, len(all))
			for _, c := range all {
				if in.Status != nil && c.Status != *in.Status {
					continue
				}
				items = append(items, d.toNewsletterCampaignV1(c))
			}
			sort.Slice(items, func(i, j int) bool { return items[i].ID > items[j].ID })
			return paginate(items, in.Page,
				func(c newsletterCampaignV1) newsletterCampaignCursor { return newsletterCampaignCursor{ID: c.ID} },
				func(c newsletterCampaignV1, k newsletterCampaignCursor) bool { return c.ID < k.ID })
		}),
		api.Define(api.Operation{
			Name: "get_newsletter_campaign", Method: http.MethodGet, Path: "/api/v1/campaigns/{id}",
			Scope:   apitokens.ScopeNewsletterRead,
			Summary: "One newsletter campaign, with its Markdown body and admin link.",
		}, func(ctx context.Context, in newsletterCampaignIDIn) (newsletterCampaignDetailV1, error) {
			c, err := d.Campaigns.store.GetByID(ctx, in.ID)
			if err != nil {
				return newsletterCampaignDetailV1{}, campaignAPIError(err)
			}
			return d.toNewsletterCampaignDetailV1(c), nil
		}),
		api.Define(api.Operation{
			Name: "create_newsletter_draft", Method: http.MethodPost, Path: "/api/v1/campaigns",
			Scope:       apitokens.ScopeNewsletterWrite,
			Summary:     "Create a newsletter campaign as a draft. It is never sent from here: the user reviews, test-sends and sends it in the admin, at admin_url.",
			Description: "Validated exactly as the admin's new-campaign form is. Nothing is emailed and nothing is public. Pass an idempotency key so a retried create does not make a second draft.",
			Idempotency: true,
			Status:      http.StatusCreated,
		}, func(ctx context.Context, in createNewsletterDraftIn) (newsletterCampaignDetailV1, error) {
			c, err := d.Campaigns.create(ctx, "", nil, createCampaignRequest{
				Name: in.Name, Subject: in.Subject, Preheader: in.Preheader, BodyMD: in.BodyMD,
				AudienceMode: in.AudienceMode, InterestIDs: in.InterestIDs, NewsletterMonth: in.NewsletterMonth,
			})
			if err != nil {
				return newsletterCampaignDetailV1{}, campaignAPIError(err)
			}
			return d.toNewsletterCampaignDetailV1(c), nil
		}),
		api.Define(api.Operation{
			Name: "update_newsletter_draft", Method: http.MethodPatch, Path: "/api/v1/campaigns/{id}",
			Scope:       apitokens.ScopeNewsletterWrite,
			Summary:     "Change a newsletter draft; only the fields sent change.",
			Description: "Only a draft can be changed: anything scheduled, sending or sent is a 409. Never sends or schedules; the user does that in the admin.",
		}, func(ctx context.Context, in updateNewsletterDraftIn) (newsletterCampaignDetailV1, error) {
			if in.Name == nil && in.Subject == nil && in.Preheader == nil && in.BodyMD == nil &&
				in.AudienceMode == nil && in.InterestIDs == nil {
				return newsletterCampaignDetailV1{}, api.Validation(map[string]string{"body": "send at least one field"})
			}
			c, err := d.Campaigns.patch(ctx, "", nil, in.ID, patchCampaignRequest{
				Name: in.Name, Subject: in.Subject, Preheader: in.Preheader, BodyMD: in.BodyMD,
				AudienceMode: in.AudienceMode, InterestIDs: in.InterestIDs,
			}, true)
			if err != nil {
				return newsletterCampaignDetailV1{}, campaignAPIError(err)
			}
			return d.toNewsletterCampaignDetailV1(c), nil
		}),
	}
}
