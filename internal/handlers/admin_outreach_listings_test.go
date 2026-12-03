package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/brennanMKE/OpenCircuitSF/internal/audit"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
	"github.com/brennanMKE/OpenCircuitSF/internal/shortlinks"
	"github.com/brennanMKE/OpenCircuitSF/internal/workshops"
)

type testListingLink struct {
	Source   string  `json:"source"`
	Label    string  `json:"label"`
	ShortURL *string `json:"short_url"`
}

type testListingReport struct {
	Created bool            `json:"created"`
	Link    testListingLink `json:"link"`
	Failed  *struct {
		Kind   string `json:"kind"`
		Label  string `json:"label"`
		Reason string `json:"reason"`
	} `json:"failed"`
	Links []testListingLink `json:"links"`
}

func (e *outreachEnv) listingLink(t *testing.T, w workshops.Workshop, body string) testListingReport {
	t.Helper()
	code, b := e.do(t, http.MethodPost, e.linksPath(w, "listing-links"), body)
	if code != http.StatusOK {
		t.Fatalf("listing-links = %d (%s)", code, b)
	}
	return decodeOutreach[testListingReport](t, b)
}

func (e *outreachEnv) listingRowCount(t *testing.T, w workshops.Workshop) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM outreach_listing_links l JOIN outreach o ON o.id = l.outreach_id WHERE o.workshop_id = $1`, w.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAdminOutreachListingLink_MakesLumaLinkOnce(t *testing.T) {
	e := newOutreachEnv(t, true)
	w := seedOutreachWorkshop(t, e.pool, e.ws, "published")
	p := e.start(t, w)
	first := e.listingLink(t, w, "")
	if !first.Created || first.Link.Source != "luma" || first.Link.ShortURL == nil || !strings.Contains(*first.Link.ShortURL, "/u/") {
		t.Fatalf("first = %+v", first)
	}
	if first.Failed != nil {
		t.Errorf("failed = %+v", first.Failed)
	}
	req := e.links.links[len(e.links.links)-1]
	src, _ := outreach.ListingSourceByName("luma")
	if req.UTMSource != "luma" || req.UTMMedium != "referral" || req.UTMCampaign != w.Slug || req.CampaignSlug != p.Outreach.CampaignSlug || req.Key != "" ||
		req.DestinationURL != outreach.ListingDestinationURL("https://site.example.test", w.Slug, src) {
		t.Errorf("request = %+v", req)
	}
	before := len(e.links.links)
	second := e.listingLink(t, w, `{"source":"luma"}`)
	if second.Created || second.Link.ShortURL == nil || *second.Link.ShortURL != *first.Link.ShortURL {
		t.Errorf("second = %+v", second)
	}
	if len(e.links.links) != before {
		t.Errorf("second call made %d ShortLinks calls", len(e.links.links)-before)
	}
	var n int
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action = $1 AND metadata->>'outreach_id' = $2`,
		audit.ActionOutreachListingLinkCreated, fmt.Sprint(p.Outreach.ID)).Scan(&n)
	if n != 1 {
		t.Errorf("audit rows = %d, want 1", n)
	}
}

func TestAdminOutreachListingLink_OtherSource(t *testing.T) {
	e := newOutreachEnv(t, true)
	w := seedOutreachWorkshop(t, e.pool, e.ws, "published")
	e.start(t, w)
	luma := e.listingLink(t, w, "")
	meetup := e.listingLink(t, w, `{"source":"meetup"}`)
	if !meetup.Created || meetup.Link.Source != "meetup" || meetup.Link.ShortURL == nil || *meetup.Link.ShortURL == *luma.Link.ShortURL {
		t.Fatalf("meetup = %+v", meetup)
	}
	if len(meetup.Links) != 3 || meetup.Links[0].ShortURL == nil || meetup.Links[1].ShortURL == nil || meetup.Links[2].ShortURL != nil {
		t.Errorf("links = %+v", meetup.Links)
	}
	if e.listingRowCount(t, w) != 2 {
		t.Errorf("rows = %d, want 2", e.listingRowCount(t, w))
	}
}

type testListingPanel struct {
	ListingLinks []testListingLink `json:"listing_links"`
}

func (e *outreachEnv) listingPanel(t *testing.T, w workshops.Workshop) testListingPanel {
	t.Helper()
	code, b := e.do(t, http.MethodGet, fmt.Sprintf("/admin/workshops/%d/outreach", w.ID), "")
	if code != http.StatusOK {
		t.Fatalf("panel = %d (%s)", code, b)
	}
	return decodeOutreach[testListingPanel](t, b)
}

func TestAdminOutreachListingLink_PanelRows(t *testing.T) {
	e := newOutreachEnv(t, true)
	w := seedOutreachWorkshop(t, e.pool, e.ws, "published")
	pre := e.listingPanel(t, w)
	if len(pre.ListingLinks) != 3 {
		t.Fatalf("before start: %+v", pre.ListingLinks)
	}
	for _, l := range pre.ListingLinks {
		if l.ShortURL != nil {
			t.Errorf("before start: %+v", l)
		}
	}
	e.start(t, w)
	if got := e.listingPanel(t, w).ListingLinks; len(got) != 3 || got[0].ShortURL != nil {
		t.Errorf("after start: %+v", got)
	}
	e.listingLink(t, w, "")
	got := e.listingPanel(t, w).ListingLinks
	if len(got) != 3 || got[0].Source != "luma" || got[0].Label != "Luma" || got[0].ShortURL == nil || got[1].ShortURL != nil {
		t.Errorf("after making luma: %+v", got)
	}
}

func TestAdminOutreachListingLink_Refusals(t *testing.T) {
	e := newOutreachEnv(t, true)
	w := seedOutreachWorkshop(t, e.pool, e.ws, "published")
	if code, b := e.do(t, http.MethodPost, e.linksPath(w, "listing-links"), ""); code != http.StatusConflict {
		t.Errorf("not started = %d (%s)", code, b)
	}
	e.start(t, w)
	if code, b := e.do(t, http.MethodPost, e.linksPath(w, "listing-links"), `{"source":"twitter"}`); code != http.StatusBadRequest {
		t.Errorf("unknown source = %d (%s)", code, b)
	}
	d := seedOutreachWorkshop(t, e.pool, e.ws, "draft")
	e.start(t, d)
	if code, b := e.do(t, http.MethodPost, e.linksPath(d, "listing-links"), ""); code != http.StatusConflict {
		t.Errorf("draft = %d (%s)", code, b)
	}
	if code, b := e.do(t, http.MethodPost, "/admin/workshops/999999999/outreach/listing-links", ""); code != http.StatusNotFound {
		t.Errorf("unknown id = %d (%s)", code, b)
	}
	off := newOutreachEnv(t, false)
	w2 := seedOutreachWorkshop(t, off.pool, off.ws, "published")
	off.start(t, w2)
	if code, b := off.do(t, http.MethodPost, off.linksPath(w2, "listing-links"), ""); code != http.StatusServiceUnavailable {
		t.Errorf("disabled = %d (%s)", code, b)
	}
}

func TestAdminOutreachListingLink_FailureReportedThenRetried(t *testing.T) {
	e := newOutreachEnv(t, true)
	w := seedOutreachWorkshop(t, e.pool, e.ws, "published")
	e.start(t, w)
	e.links.linkErrForSource = map[string]error{"luma": shortlinks.ErrRateLimited}
	r := e.listingLink(t, w, "")
	if r.Created || r.Failed == nil || r.Failed.Kind != "listing" || r.Failed.Reason != "rate_limited" || r.Link.ShortURL != nil {
		t.Fatalf("failed report = %+v", r)
	}
	if e.listingRowCount(t, w) != 0 {
		t.Error("a failed call wrote a row")
	}
	e.links.mu.Lock()
	e.links.linkErrForSource = nil
	e.links.mu.Unlock()
	if r := e.listingLink(t, w, ""); !r.Created || r.Failed != nil {
		t.Errorf("retry = %+v", r)
	}
}

func (e *outreachEnv) lumaKey(t *testing.T, w workshops.Workshop) string {
	t.Helper()
	var k string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT l.short_link_key FROM outreach_listing_links l JOIN outreach o ON o.id = l.outreach_id WHERE o.workshop_id = $1 AND l.source = 'luma'`, w.ID).Scan(&k); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestAdminOutreachListingLink_ClicksInResults(t *testing.T) {
	e := newOutreachEnv(t, true)
	w := seedOutreachWorkshop(t, e.pool, e.ws, "published")
	e.start(t, w)
	e.listingLink(t, w, "")
	e.links.statsRollup = &shortlinks.CampaignRollup{ClickCount: 4, ByLink: []shortlinks.LinkBucket{{Key: e.lumaKey(t, w), Count: 4}}}
	code, b := e.do(t, http.MethodGet, fmt.Sprintf("/admin/workshops/%d/outreach/results", w.ID), "")
	if code != http.StatusOK {
		t.Fatalf("results = %d (%s)", code, b)
	}
	res := decodeOutreach[struct {
		Totals *struct {
			ListingClicks   int64 `json:"listing_clicks"`
			UnmatchedClicks int64 `json:"unmatched_clicks"`
		} `json:"totals"`
		ListingLinks []struct {
			Source string `json:"source"`
			Clicks *int64 `json:"clicks"`
		} `json:"listing_links"`
	}](t, b)
	if len(res.ListingLinks) != 1 || res.ListingLinks[0].Source != "luma" || res.ListingLinks[0].Clicks == nil || *res.ListingLinks[0].Clicks != 4 {
		t.Errorf("listing_links = %+v", res.ListingLinks)
	}
	if res.Totals == nil || res.Totals.ListingClicks != 4 || res.Totals.UnmatchedClicks != 0 {
		t.Errorf("totals = %+v (%s)", res.Totals, b)
	}
}

func TestAdminOutreachListingLink_SummaryBySource(t *testing.T) {
	e := newOutreachEnv(t, true)
	w := seedOutreachWorkshop(t, e.pool, e.ws, "published")
	e.start(t, w)
	e.listingLink(t, w, "")
	e.links.statsRollup = &shortlinks.CampaignRollup{ClickCount: 4, ByLink: []shortlinks.LinkBucket{{Key: e.lumaKey(t, w), Count: 4}}}
	code, b := e.do(t, http.MethodGet, "/admin/outreach-results", "")
	if code != http.StatusOK {
		t.Fatalf("summary = %d (%s)", code, b)
	}
	sum := decodeOutreach[struct {
		Rows []struct {
			WorkshopID    int64                  `json:"workshop_id"`
			ListingClicks []summaryListingClicks `json:"listing_clicks"`
		} `json:"rows"`
	}](t, b)
	found := false
	for _, r := range sum.Rows {
		if r.WorkshopID != w.ID {
			continue
		}
		found = true
		if len(r.ListingClicks) != 1 || r.ListingClicks[0] != (summaryListingClicks{Source: "luma", Label: "Luma", Clicks: 4}) {
			t.Errorf("listing_clicks = %+v", r.ListingClicks)
		}
	}
	if !found {
		t.Errorf("no row for the workshop (%s)", b)
	}
}
