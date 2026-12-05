package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/api/apitest"
	"github.com/brennanMKE/OpenCircuitSF/internal/apitokens"
	"github.com/brennanMKE/OpenCircuitSF/internal/audit"
	"github.com/brennanMKE/OpenCircuitSF/internal/interests"
	"github.com/brennanMKE/OpenCircuitSF/internal/mailing"
	"github.com/brennanMKE/OpenCircuitSF/internal/mcpserver"
	"github.com/brennanMKE/OpenCircuitSF/internal/mcpserver/mcptest"
	"github.com/brennanMKE/OpenCircuitSF/internal/middleware"
)

type v1NewsletterEnv struct {
	pool       *pgxpool.Pool
	reg        *api.Registry
	api        http.Handler
	write      string
	writeTok   apitokens.Token
	read       string
	eventsW    string
	interestID int64
}

func newV1NewsletterEnv(t *testing.T) *v1NewsletterEnv {
	t.Helper()
	pool := interestsTestPool(t)
	drafts := NewCampaignDrafts(mailing.NewCampaignStore(pool), audit.New(pool))
	d := V1Deps{BaseURL: "https://site.example.test/", Campaigns: drafts}
	reg := v1TestRegistry(pool, newsletterOperations(d)...)
	h := api.NewHTTPRouter(reg, api.RouterDeps{Resolver: apitokens.NewStore(pool), Limiter: middleware.NewAPITokenRateLimiter(), BaseURL: "http://example.test"})
	in, err := interests.NewStore(pool).Create(context.Background(), testInterestSlug(t, pool), "Zz v1 newsletter interest", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	write, wt := v1TestKey(t, pool, apitokens.ScopeNewsletterWrite)
	read, _ := v1TestKey(t, pool, apitokens.ScopeNewsletterRead)
	ew, _ := v1TestKey(t, pool, apitokens.ScopeEventsWrite)
	return &v1NewsletterEnv{pool: pool, reg: reg, api: h, write: write, writeTok: wt, read: read, eventsW: ew, interestID: in.ID}
}

func (e *v1NewsletterEnv) call(t *testing.T, method, path, secret, body string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.api, method, path, secret, body, hdr...)
}

// create POSTs a draft and requires a 201; the row is cleaned up.
func (e *v1NewsletterEnv) create(t *testing.T, subject, extra string) newsletterCampaignDetailV1 {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"subject":%q,"body_md":"Hello **world**","audience_mode":"all"%s}`, uniqueAdminCampaignName(t), subject, extra)
	rec := e.call(t, http.MethodPost, "/api/v1/campaigns", e.write, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	c := v1Decode[newsletterCampaignDetailV1](t, rec)
	cleanupAdminCampaign(t, e.pool, c.ID)
	return c
}

func uniqueNewsletterSubject(t *testing.T) string {
	t.Helper()
	return "Zz v1 newsletter " + uniqueAdminCampaignName(t)
}

func TestV1Newsletter_CreateDraft(t *testing.T) {
	e := newV1NewsletterEnv(t)
	c := e.create(t, uniqueNewsletterSubject(t), "")
	if c.Status != mailing.CampaignStatusDraft || !c.Editable {
		t.Errorf("status=%q editable=%v, want draft/true", c.Status, c.Editable)
	}
	if want := fmt.Sprintf("https://site.example.test/admin#/campaigns/%d", c.ID); c.AdminURL != want {
		t.Errorf("admin_url = %q, want %q", c.AdminURL, want)
	}
	if c.BodyMD != "Hello **world**" {
		t.Errorf("body_md = %q", c.BodyMD)
	}
	rows := v1AuditRows(t, e.pool, audit.ActionEmailCampaignCreated, e.writeTok.ID)
	var mine int
	for _, r := range rows {
		if r.TargetID != nil && *r.TargetID == c.ID {
			mine++
			if r.ActorID != nil {
				t.Errorf("audit actor_id = %d, want nil for a token", *r.ActorID)
			}
		}
	}
	if mine != 1 {
		t.Errorf("%d created audit rows for the draft, want 1", mine)
	}
	var createdBy *int64
	if err := e.pool.QueryRow(context.Background(), `SELECT created_by FROM email_campaigns WHERE id = $1`, c.ID).Scan(&createdBy); err != nil {
		t.Fatal(err)
	}
	if createdBy != nil {
		t.Errorf("created_by = %d, want NULL", *createdBy)
	}

	body := fmt.Sprintf(`{"name":%q,"subject":%q,"body_md":"b","audience_mode":"any_of","interest_ids":[%d]}`,
		uniqueAdminCampaignName(t), uniqueNewsletterSubject(t), e.interestID)
	rec := e.call(t, http.MethodPost, "/api/v1/campaigns", e.write, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("any_of create = %d %s", rec.Code, rec.Body)
	}
	got := v1Decode[newsletterCampaignDetailV1](t, rec)
	cleanupAdminCampaign(t, e.pool, got.ID)
	if len(got.InterestIDs) != 1 || got.InterestIDs[0] != e.interestID {
		t.Errorf("interest_ids = %v", got.InterestIDs)
	}
}

func TestV1Newsletter_CreateIsIdempotent(t *testing.T) {
	e := newV1NewsletterEnv(t)
	subject := uniqueNewsletterSubject(t)
	key := "nl-0759-" + uniqueAdminCampaignName(t)
	body := fmt.Sprintf(`{"name":%q,"subject":%q,"body_md":"b","audience_mode":"all"}`, uniqueAdminCampaignName(t), subject)
	first := e.call(t, http.MethodPost, "/api/v1/campaigns", e.write, body, "Idempotency-Key", key)
	if first.Code != http.StatusCreated {
		t.Fatalf("first = %d %s", first.Code, first.Body)
	}
	c1 := v1Decode[newsletterCampaignDetailV1](t, first)
	cleanupAdminCampaign(t, e.pool, c1.ID)
	second := e.call(t, http.MethodPost, "/api/v1/campaigns", e.write, body, "Idempotency-Key", key)
	if second.Code != http.StatusCreated {
		t.Fatalf("retry = %d %s", second.Code, second.Body)
	}
	if c2 := v1Decode[newsletterCampaignDetailV1](t, second); c2.ID != c1.ID {
		t.Errorf("retry id = %d, want %d", c2.ID, c1.ID)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM email_campaigns WHERE subject = $1`, subject).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d campaigns with the subject, want 1", n)
	}
	var created int
	for _, r := range v1AuditRows(t, e.pool, audit.ActionEmailCampaignCreated, e.writeTok.ID) {
		if r.TargetID != nil && *r.TargetID == c1.ID {
			created++
		}
	}
	if created != 1 {
		t.Errorf("%d created audit rows, want 1", created)
	}
	other := fmt.Sprintf(`{"name":%q,"subject":%q,"body_md":"different","audience_mode":"all"}`, uniqueAdminCampaignName(t), subject)
	rec := e.call(t, http.MethodPost, "/api/v1/campaigns", e.write, other, "Idempotency-Key", key)
	if d := apitest.ErrorOf(t, rec.Body.Bytes()); rec.Code != http.StatusConflict || d.Code != api.CodeConflict {
		t.Errorf("same key, other body = %d %+v, want conflict", rec.Code, d)
	}
}

func TestV1Newsletter_CreateValidationMatchesAdmin(t *testing.T) {
	e := newV1NewsletterEnv(t)
	missing := e.interestID + 1000000
	var exists bool
	if err := e.pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM interests WHERE id = $1)`, missing).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatalf("interest %d unexpectedly exists", missing)
	}
	s := uniqueNewsletterSubject(t)
	cases := []struct {
		name, body, field, msg string
	}{
		{"missing name", fmt.Sprintf(`{"subject":%q,"body_md":"b"}`, s), "name", "name is required"},
		{"blank subject", `{"name":"n","subject":"  ","body_md":"b"}`, "subject", "subject is required"},
		{"blank body", fmt.Sprintf(`{"name":"n","subject":%q,"body_md":" "}`, s), "body_md", "body_md is required"},
		{"any_of without interests", fmt.Sprintf(`{"name":"n","subject":%q,"body_md":"b","audience_mode":"any_of"}`, s),
			"interest_ids", campaignAudienceErrorMessage(mailing.ErrCampaignInterestsRequired)},
		{"unknown interest", fmt.Sprintf(`{"name":"n","subject":%q,"body_md":"b","audience_mode":"any_of","interest_ids":[%d]}`, s, missing),
			"interest_ids", "one or more interest ids do not exist"},
		{"bad month", fmt.Sprintf(`{"name":"n","subject":%q,"body_md":"b","audience_mode":"all","newsletter_month":"2026-13"}`, s),
			"newsletter_month", "newsletter_month must be YYYY-MM"},
		{"bad mode", fmt.Sprintf(`{"name":"n","subject":%q,"body_md":"b","audience_mode":"bogus"}`, s),
			"audience_mode", campaignAudienceErrorMessage(mailing.ErrUnknownAudienceMode)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.call(t, http.MethodPost, "/api/v1/campaigns", e.write, tc.body)
			d := apitest.ErrorOf(t, rec.Body.Bytes())
			if rec.Code != http.StatusBadRequest || d.Code != api.CodeValidation || d.Fields[tc.field] != tc.msg {
				t.Errorf("= %d %+v, want 400 validation %s=%q", rec.Code, d, tc.field, tc.msg)
			}
		})
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM email_campaigns WHERE subject = $1`, s).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d campaigns created by invalid requests, want 0", n)
	}
}

func TestV1Newsletter_UpdateOnlyWhileDraft(t *testing.T) {
	e := newV1NewsletterEnv(t)
	for _, status := range []string{mailing.CampaignStatusScheduled, mailing.CampaignStatusSent} {
		t.Run(status, func(t *testing.T) {
			c := e.create(t, uniqueNewsletterSubject(t), "")
			path := fmt.Sprintf("/api/v1/campaigns/%d", c.ID)
			newSubject := c.Subject + " (edited)"
			rec := e.call(t, http.MethodPatch, path, e.write, fmt.Sprintf(`{"subject":%q}`, newSubject))
			if rec.Code != http.StatusOK {
				t.Fatalf("patch draft = %d %s", rec.Code, rec.Body)
			}
			if got := v1Decode[newsletterCampaignDetailV1](t, rec); got.Subject != newSubject {
				t.Errorf("subject = %q, want %q", got.Subject, newSubject)
			}
			var updated int
			for _, r := range v1AuditRows(t, e.pool, audit.ActionEmailCampaignUpdated, e.writeTok.ID) {
				if r.TargetID != nil && *r.TargetID == c.ID {
					updated++
				}
			}
			if updated != 1 {
				t.Errorf("%d updated audit rows, want 1", updated)
			}
			if rec := e.call(t, http.MethodPatch, path, e.write, `{}`); rec.Code != http.StatusBadRequest {
				t.Errorf("empty patch = %d %s, want 400", rec.Code, rec.Body)
			}

			forceAdminCampaignStatus(t, e.pool, c.ID, status)
			rec = e.call(t, http.MethodPatch, path, e.write, `{"subject":"should not apply"}`)
			if d := apitest.ErrorOf(t, rec.Body.Bytes()); rec.Code != http.StatusConflict || d.Code != api.CodeConflict {
				t.Errorf("patch %s = %d %+v, want 409 conflict", status, rec.Code, d)
			}
			got, err := mailing.NewCampaignStore(e.pool).GetByID(context.Background(), c.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Subject != newSubject {
				t.Errorf("subject after refused patch = %q, want %q", got.Subject, newSubject)
			}
		})
	}
	c := e.create(t, uniqueNewsletterSubject(t), "")
	rec := e.call(t, http.MethodPatch, fmt.Sprintf("/api/v1/campaigns/%d", c.ID+1000000), e.write, `{"subject":"x"}`)
	if d := apitest.ErrorOf(t, rec.Body.Bytes()); rec.Code != http.StatusNotFound || d.Code != api.CodeNotFound {
		t.Errorf("unknown id = %d %+v, want 404", rec.Code, d)
	}
}

func TestV1Newsletter_ListAndGet(t *testing.T) {
	e := newV1NewsletterEnv(t)
	a := e.create(t, uniqueNewsletterSubject(t), "")
	b := e.create(t, uniqueNewsletterSubject(t), "")

	rec := e.call(t, http.MethodGet, "/api/v1/campaigns?limit=200", e.read, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	var raw struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, it := range raw.Items {
		var id int64
		_ = json.Unmarshal(it["id"], &id)
		if id != a.ID {
			continue
		}
		found = true
		if _, has := it["body_md"]; has {
			t.Error("list item carries body_md")
		}
		var u string
		_ = json.Unmarshal(it["admin_url"], &u)
		if u != a.AdminURL {
			t.Errorf("list admin_url = %q, want %q", u, a.AdminURL)
		}
	}
	if !found {
		t.Errorf("list does not contain draft %d", a.ID)
	}

	ids := func(q string) []int64 {
		t.Helper()
		rec := e.call(t, http.MethodGet, "/api/v1/campaigns"+q, e.read, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list%s = %d %s", q, rec.Code, rec.Body)
		}
		l := v1Decode[api.List[newsletterCampaignV1]](t, rec)
		out := make([]int64, 0, len(l.Items))
		for _, c := range l.Items {
			out = append(out, c.ID)
		}
		return out
	}
	contains := func(s []int64, id int64) bool {
		for _, v := range s {
			if v == id {
				return true
			}
		}
		return false
	}
	if !contains(ids("?status=draft&limit=200"), a.ID) {
		t.Error("?status=draft excludes the draft")
	}
	if contains(ids("?status=sent&limit=200"), a.ID) {
		t.Error("?status=sent includes the draft")
	}
	if rec := e.call(t, http.MethodGet, "/api/v1/campaigns?status=bogus", e.read, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("?status=bogus = %d, want 400", rec.Code)
	}

	// Newest first: b, then a, across two pages of one.
	rec = e.call(t, http.MethodGet, "/api/v1/campaigns?status=draft&limit=1", e.read, "")
	l := v1Decode[api.List[newsletterCampaignV1]](t, rec)
	if len(l.Items) != 1 || l.NextCursor == nil {
		t.Fatalf("limit=1: %d items, next %v", len(l.Items), l.NextCursor)
	}
	if l.Items[0].ID < b.ID {
		t.Errorf("first page id %d, want >= newest draft %d", l.Items[0].ID, b.ID)
	}
	rec = e.call(t, http.MethodGet, "/api/v1/campaigns?status=draft&limit=1&cursor="+*l.NextCursor, e.read, "")
	if next := v1Decode[api.List[newsletterCampaignV1]](t, rec); len(next.Items) != 1 || next.Items[0].ID >= l.Items[0].ID {
		t.Errorf("second page = %+v, want one older item", next.Items)
	}

	rec = e.call(t, http.MethodGet, fmt.Sprintf("/api/v1/campaigns/%d", a.ID), e.read, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get = %d %s", rec.Code, rec.Body)
	}
	if got := v1Decode[newsletterCampaignDetailV1](t, rec); got.BodyMD != "Hello **world**" || got.ID != a.ID {
		t.Errorf("get = %+v", got)
	}
}

func TestV1Newsletter_Scopes(t *testing.T) {
	e := newV1NewsletterEnv(t)
	body := fmt.Sprintf(`{"name":"n","subject":%q,"body_md":"b","audience_mode":"all"}`, uniqueNewsletterSubject(t))
	if rec := e.call(t, http.MethodPost, "/api/v1/campaigns", e.read, body); rec.Code != http.StatusForbidden {
		t.Errorf("read key create = %d, want 403", rec.Code)
	}
	if rec := e.call(t, http.MethodGet, "/api/v1/campaigns", e.eventsW, ""); rec.Code != http.StatusForbidden {
		t.Errorf("events:write key list = %d, want 403", rec.Code)
	}
	if rec := e.call(t, http.MethodGet, "/api/v1/campaigns", e.write, ""); rec.Code != http.StatusOK {
		t.Errorf("write key list = %d, want 200", rec.Code)
	}
}

func TestV1Newsletter_MCPToolsAndIdempotency(t *testing.T) {
	e := newV1NewsletterEnv(t)
	mcpH := mcpserver.NewHandler(mcpserver.Deps{Registry: e.reg, Resolver: apitokens.NewStore(e.pool), Limiter: middleware.NewAPITokenRateLimiter()})
	cs := mcptest.Connect(t, mcpH, e.write)

	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"list_newsletter_campaigns": false, "get_newsletter_campaign": false, "create_newsletter_draft": false, "update_newsletter_draft": false}
	for _, tool := range tools.Tools {
		if _, ok := want[tool.Name]; ok {
			want[tool.Name] = true
		}
		b, _ := json.Marshal(tool.InputSchema)
		var s struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		_ = json.Unmarshal(b, &s)
		_, has := s.Properties[mcpserver.IdempotencyKeyArg]
		if has != (tool.Name == "create_newsletter_draft") {
			t.Errorf("%s: %s in schema = %v", tool.Name, mcpserver.IdempotencyKeyArg, has)
		}
		if tool.Name == "create_newsletter_draft" && (!strings.Contains(tool.Description, "never sent") || !strings.Contains(tool.Description, "admin")) {
			t.Errorf("create_newsletter_draft description = %q, want it to say never sent and admin", tool.Description)
		}
		n := tool.Name
		if (strings.Contains(n, "newsletter") || strings.Contains(n, "campaign")) &&
			(strings.Contains(n, "send") || strings.Contains(n, "schedule") || strings.Contains(n, "delete")) {
			t.Errorf("tool %q looks like a send path", n)
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("tool %s missing", name)
		}
	}

	subject := uniqueNewsletterSubject(t)
	args := map[string]any{"name": uniqueAdminCampaignName(t), "subject": subject, "body_md": "b", "audience_mode": "all",
		mcpserver.IdempotencyKeyArg: "mcp-0759-" + uniqueAdminCampaignName(t)}
	first := mcptest.Call(t, cs, "create_newsletter_draft", args)
	if first.IsError {
		t.Fatalf("first: %s", mcptest.Text(first))
	}
	var c newsletterCampaignDetailV1
	if err := json.Unmarshal([]byte(mcptest.Text(first)), &c); err != nil {
		t.Fatalf("decode %s: %v", mcptest.Text(first), err)
	}
	cleanupAdminCampaign(t, e.pool, c.ID)
	second := mcptest.Call(t, cs, "create_newsletter_draft", args)
	if second.IsError {
		t.Fatalf("retry: %s", mcptest.Text(second))
	}
	if mcptest.Text(first) != mcptest.Text(second) {
		t.Errorf("retry returned %s, want %s", mcptest.Text(second), mcptest.Text(first))
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM email_campaigns WHERE subject = $1`, subject).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d campaigns after a retried MCP create, want 1", n)
	}
}
