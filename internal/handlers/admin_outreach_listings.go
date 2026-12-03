package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/brennanMKE/OpenCircuitSF/internal/audit"
	"github.com/brennanMKE/OpenCircuitSF/internal/middleware"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
	"github.com/brennanMKE/OpenCircuitSF/internal/shortlinks"
	"github.com/brennanMKE/OpenCircuitSF/internal/workshops"
)

// outreachListingLinkView is one listing site and the event's short URL for
// it, null until made (#0758).
type outreachListingLinkView struct {
	Source   string  `json:"source"`
	Label    string  `json:"label"`
	ShortURL *string `json:"short_url"`
}

// listingLinkViews is one row per listing site, in display order, with the
// URL from the matching stored row. A stored row for a site no longer in the
// list is appended after, labelled with its name, so it is never hidden.
func listingLinkViews(rows []outreach.ListingLink) []outreachListingLinkView {
	bySource := map[string]outreach.ListingLink{}
	for _, r := range rows {
		bySource[r.Source] = r
	}
	out := []outreachListingLinkView{}
	for _, src := range outreach.ListingSources() {
		v := outreachListingLinkView{Source: src.Name, Label: src.Label}
		if r, ok := bySource[src.Name]; ok {
			u := r.ShortURL
			v.ShortURL = &u
		}
		out = append(out, v)
	}
	for _, r := range rows {
		if _, ok := outreach.ListingSourceByName(r.Source); ok {
			continue
		}
		u := r.ShortURL
		out = append(out, outreachListingLinkView{Source: r.Source, Label: r.Source, ShortURL: &u})
	}
	return out
}

// listingLinkReport is the answer to making a listing link. Links is every
// row after the pass, so the caller needs no second read.
type listingLinkReport struct {
	Created bool                      `json:"created"`
	Link    outreachListingLinkView   `json:"link"`
	Failed  *outreachLinkFailure      `json:"failed"`
	Links   []outreachListingLinkView `json:"links"`
}

type listingLinkRequest struct {
	Source string `json:"source"`
}

// listingLinkRequest is the ShortLinks request for one listing site. No Key
// is set, so ShortLinks' de-duplication on destination heals a crash between
// the upstream call and the local insert (as postLinkRequest).
func (h *AdminOutreachHandler) listingLinkRequest(o outreach.Outreach, wk workshops.Workshop, src outreach.ListingSource) shortlinks.CreateLinkRequest {
	f := h.facts(wk)
	return shortlinks.CreateLinkRequest{
		DestinationURL: outreach.ListingDestinationURL(h.baseURL, f.Slug, src),
		Title:          wk.Title + " — " + src.Label + " listing",
		CampaignSlug:   o.CampaignSlug,
		UTMSource:      src.Name,
		UTMMedium:      outreach.ListingUTMMedium,
		UTMCampaign:    f.Slug,
		Placement:      src.Name,
	}
}

// EnsureListingLink handles POST /admin/workshops/{id}/outreach/listing-links
// (#0758): make the event's link for one listing site (luma by default),
// once. A ShortLinks failure is a 200 whose failed names it.
func (h *AdminOutreachHandler) EnsureListingLink(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	id, ok := outreachPathID(w, r)
	if !ok {
		return
	}
	var req listingLinkRequest
	if raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	} else if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}
	actorID := actor.ID
	report, err := h.ensureListingLink(r.Context(), clientIP(r), &actorID, id, req.Source)
	if err != nil {
		writeOutreachError(w, "listing link", err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

// ensureListingLink is EnsureListingLink without the transport;
// ensure_event_listing_link calls it too. Unlike hand links there is no
// started-event cutoff: a listing stays up after the event.
func (h *AdminOutreachHandler) ensureListingLink(ctx context.Context, ip string, actorID *int64, workshopID int64, source string) (listingLinkReport, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		source = outreach.DefaultListingSource
	}
	src, ok := outreach.ListingSourceByName(source)
	if !ok {
		return listingLinkReport{}, outreachRefusal(http.StatusBadRequest, "source", "unknown source: use luma, meetup or eventbrite")
	}
	if !h.linksEnabled() {
		return listingLinkReport{}, outreachRefusal(http.StatusServiceUnavailable, "", "ShortLinks is not configured")
	}
	wk, err := h.workshopFor(ctx, workshopID)
	if err != nil {
		return listingLinkReport{}, err
	}
	o, err := h.store.GetByWorkshop(ctx, workshopID)
	if errors.Is(err, outreach.ErrNotFound) {
		return listingLinkReport{}, outreachRefusal(http.StatusConflict, "", "start outreach first")
	} else if err != nil {
		return listingLinkReport{}, err
	}
	if wk.Status != "published" {
		return listingLinkReport{}, outreachRefusal(http.StatusConflict, "", "outreach is only available for a published event")
	}
	ctx = context.WithoutCancel(ctx)
	ctx, cancel := context.WithTimeout(ctx, outreachLinksTimeout)
	defer cancel()

	rows, err := h.store.ListListingLinks(ctx, o.ID)
	if err != nil {
		return listingLinkReport{}, err
	}
	views := listingLinkViews(rows)
	link := outreachListingLinkView{Source: src.Name, Label: src.Label}
	for _, v := range views {
		if v.Source == src.Name {
			link = v
		}
	}
	if link.ShortURL != nil {
		return listingLinkReport{Link: link, Links: views}, nil
	}
	fail := func(err error) listingLinkReport {
		reason := linkFailureReason(err)
		if reason == "failed" && ctx.Err() != nil {
			reason = "timeout"
		}
		return listingLinkReport{
			Link:   link,
			Links:  views,
			Failed: &outreachLinkFailure{Kind: "listing", Label: src.Label + " listing", Reason: reason},
		}
	}
	base, err := h.shortLinksBase(ctx)
	if err != nil {
		slog.Default().Error("admin_outreach: ShortLinks base lookup failed", "op", "listing link", "err", err)
		return fail(err), nil
	}
	made, err := h.links.CreateLink(ctx, h.listingLinkRequest(o, wk, src))
	if err != nil {
		slog.Default().Error("admin_outreach: creating a listing link failed", "op", "listing link", "source", src.Name, "err", err)
		return fail(err), nil
	}
	row, created, err := h.store.InsertListingLink(ctx, o.ID, src.Name, made.Key, shortlinks.ShortURL(base, made.Key))
	if err != nil {
		return listingLinkReport{}, err
	}
	if created {
		h.recordCtx(ctx, ip, audit.TargetOutreachListingLink, row.ID, audit.Entry{
			ActorID: actorID, Action: audit.ActionOutreachListingLinkCreated,
			Metadata: map[string]any{"outreach_id": o.ID, "source": src.Name, "short_link_key": row.Key},
		})
	}
	rows, err = h.store.ListListingLinks(ctx, o.ID)
	if err != nil {
		return listingLinkReport{}, err
	}
	u := row.ShortURL
	link.ShortURL = &u
	return listingLinkReport{Created: created, Link: link, Links: listingLinkViews(rows)}, nil
}

// listingLinksView is the v1 read of an event's listing links (#0758).
type listingLinksView struct {
	Links   []outreachListingLinkView `json:"links"`
	Started bool                      `json:"started"`
}

// listingLinks reads an event's listing links without a network call.
func (h *AdminOutreachHandler) listingLinks(ctx context.Context, workshopID int64) (listingLinksView, error) {
	if _, err := h.workshopFor(ctx, workshopID); err != nil {
		return listingLinksView{}, err
	}
	o, err := h.store.GetByWorkshop(ctx, workshopID)
	if errors.Is(err, outreach.ErrNotFound) {
		return listingLinksView{Links: listingLinkViews(nil)}, nil
	} else if err != nil {
		return listingLinksView{}, err
	}
	rows, err := h.store.ListListingLinks(ctx, o.ID)
	if err != nil {
		return listingLinksView{}, err
	}
	return listingLinksView{Links: listingLinkViews(rows), Started: true}, nil
}
