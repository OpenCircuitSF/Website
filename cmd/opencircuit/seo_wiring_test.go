package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/brennanMKE/OpenCircuitSF/internal/audit"
	"github.com/brennanMKE/OpenCircuitSF/internal/auth"
	"github.com/brennanMKE/OpenCircuitSF/internal/config"
	"github.com/brennanMKE/OpenCircuitSF/internal/db"
	"github.com/brennanMKE/OpenCircuitSF/internal/eventtypes"
	"github.com/brennanMKE/OpenCircuitSF/internal/handlers"
	"github.com/brennanMKE/OpenCircuitSF/internal/mailing"
	"github.com/brennanMKE/OpenCircuitSF/internal/middleware"
	"github.com/brennanMKE/OpenCircuitSF/internal/seo"
	"github.com/brennanMKE/OpenCircuitSF/internal/testdb"
	"github.com/brennanMKE/OpenCircuitSF/internal/venues"
	"github.com/brennanMKE/OpenCircuitSF/internal/workshops"
)

// TestMountAndServe_WorkshopMutationInvalidatesSharedSEOSite is #0054's
// binding proof, carried in from #0051's review Ruling 1: that
// AdminWorkshopsHandler's cache invalidator and the *seo.Site mountAndServe
// mounts at GET /events/{slug} and GET /sitemap.xml are the SAME
// instance, not two independently-constructed ones. A counting fake inside
// internal/handlers (as admin_workshops_test.go already has) cannot show
// this -- it only proves Invalidate gets CALLED, never that the object it's
// called on is the one anything actually reads from. This test
// runs the real production wiring shape (buildSEOSite -> the same *seo.Site
// handed to both NewAdminWorkshopsHandler and mountAndServe) through a real
// HTTP listener, exactly as cmd/opencircuit's other *_wiring_test.go files
// do for their own guarantees.
//
// It also pins #0051's carried-in #0073 checkbox for the REAL WorkshopSource
// adapter (workshop_seo_source.go), not just the fakes seo_test.go already
// covers. Option 1 (the "workshop:"+slug cache key, bounded by
// maxCacheEntries) was already the shape #0051 landed inside internal/seo
// itself; this test's job is to observe its ACTUAL behavior against a real,
// DB-backed WorkshopSource by counting WorkshopBySlug calls across N
// repeated requests inside the TTL. Read literally, internal/seo/seo.go's
// Render doc comment says a repeat request re-reads the source every time
// ("no longer skips that lookup on a cache hit") -- only the
// substitution/escaping step and the unbounded-key-growth defect are what
// the cache actually fixes. This test's count (5 calls for 5 requests, not
// 1) pins exactly that: it is what distinguishes option 1 from option 2 (an
// in-memory published-workshop map, under which per-request store reads
// would mostly disappear) -- so a future change that silently swaps the
// chosen option, or reintroduces a per-path cache that skips the lookup
// entirely, shows up here as a call-count change instead of passing
// unnoticed.
//
// How this test was confirmed to actually fail on broken wiring (not just
// pass on correct wiring, which proves nothing on its own): run once with
// adminWorkshopsH constructed with a nil invalidator (mirroring #0051's old
// literal nil) -- the post-mutation GET below then still returns the STALE
// title, and the test fails at that assertion. Run again with mountAndServe
// handed a SEPARATE *seo.Site (via buildSEOSite(cfg, source) called a second
// time) instead of the one passed to NewAdminWorkshopsHandler -- the mutation
// invalidates a cache nothing reads from, and the same assertion fails the
// same way. Both were exercised by hand against this test body during
// implementation and reverted; see #0054's Verification section in
// issues/0054.md for the transcript.
//
// Scope note (#0054's phase-3 review, finding 3): this test rebuilds the
// production wiring shape BY HAND inside the test body -- it constructs its
// own site/adminWorkshopsH and calls mountAndServe directly -- rather than
// exercising servePostgres itself. It proves the seam works when the same
// *seo.Site is threaded to both call sites, matching every other
// *_wiring_test.go in this package, but it does not pin servePostgres's own
// wiring: a future edit that reintroduces a literal nil or a second
// buildSEOSite call inside main.go's servePostgres would not be caught here.
func TestMountAndServe_WorkshopMutationInvalidatesSharedSEOSite(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping live DB integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), wiringDBConnectTimeout)
	defer cancel()

	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	// Truncate on both ends -- mirrors admin_wiring_test.go and
	// shutdown_budget_wiring_test.go's convention -- so a second run
	// against the same database doesn't die on
	// sessions_token_key (this test used a fixed admin token and never
	// cleaned up, which is exactly what broke re-runs; see #0054's
	// Review notes finding 2).
	registerWiringTest(t)
	t.Cleanup(func() {
		truncateAdminWiringTables(t, pool)
		pool.Close()
	})
	truncateAdminWiringTables(t, pool)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("close probe listener: %v", err)
	}

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	cfg := &config.Config{
		Port:             port,
		BaseURL:          baseURL,
		WebAuthnRPID:     "localhost",
		WebAuthnRPOrigin: baseURL,
	}

	store := auth.NewStore(pool)
	auditLogger := audit.New(pool)
	workshopsStore := workshops.NewStore(pool)

	// bySlugCalls counts real WorkshopBySlug calls through the production
	// adapter (workshop_seo_source.go), pinning #0073's cache-by-bucket fix
	// against a real, DB-backed source rather than seo_test.go's in-memory
	// fakes.
	var bySlugCalls int64
	source := countingWorkshopSource{
		inner:       workshopSEOSource{store: workshopsStore},
		bySlugCalls: &bySlugCalls,
	}
	site, err := buildSEOSite(cfg, source, nil)
	if err != nil {
		t.Fatalf("build seo site: %v", err)
	}

	// The production shape (#0054): the SAME *seo.Site is handed to
	// AdminWorkshopsHandler as its invalidator AND to mountAndServe below.
	adminWorkshopsH := handlers.NewAdminWorkshopsHandler(workshopsStore, site, mailing.NewCampaignStore(pool), auditLogger, cfg.BaseURL)

	requireSession := middleware.RequireSession(store)
	requireAdmin := func(next http.Handler) http.Handler {
		return requireSession(middleware.RequireAdmin(next))
	}

	adminID := seedAdminWiringUser(t, pool, fmt.Sprintf("seo-wiring-admin-%d@example.com", testdb.Unique()), true)
	seedAdminWiringSession(t, pool, adminID, "seo-wiring-admin-token")

	errCh := make(chan error, 1)
	ready := make(chan struct{})
	go func() {
		errCh <- mountAndServe(cfg, pool,
			nil, nil, nil, nil, nil, nil, nil, nil, /* adminInterestsH: not exercised by this test */
			nil, /* adminSubscribersH: not exercised by this test */
			nil, /* adminImportsH: not exercised */
			nil, /* adminPendingH: not exercised by this test */
			nil, /* adminSuppressionsH: not exercised by this test */
			nil, /* adminDeliverabilityH: not exercised by this test */
			nil, /* adminCampaignsH: not exercised by this test */
			nil, /* adminCampaignAudienceH: not exercised by this test */
			nil, /* adminCampaignPreviewH: not exercised by this test */
			nil, /* adminCampaignPreflightH: not exercised by this test */
			nil, /* adminCampaignStatsH: not exercised by this test */
			nil, /* adminCampaignArchiveH: not exercised by this test */
			adminWorkshopsH,
			nil,           /* adminMediaH: not exercised by this test */
			nil,           /* adminDashboardH: not exercised by this test */
			nil,           /* adminVersionH: not exercised by this test */
			nil,           /* adminCrtCommandsH: not exercised by this test */
			nil,           /* adminOutreachH: not exercised */
			nil, nil, nil, /* eventsH, meH, subscribeH: not exercised by this test */
			nil, nil, nil, nil, /* publicInterestsH, preferencesH, confirmH, unsubscribeH: not exercised by this test */
			nil, nil, nil, /* publicWorkshopsH, publicListStatsH, publicCrtSessionH: not exercised by this test -- this test hits the SEO-rendered detail page, not the JSON API */
			nil, /* publicArchiveH: not exercised by this test */
			nil, /* sesNotifyH: not exercised by this test */
			nil, /* sesInboundH: not exercised by this test */
			nil, /* sendWorker: not exercised by this test */
			nil, /* outboxWorker: not exercised */
			nil, /* outreachPublisher: not exercised */
			nil, site,
			requireSession, requireAdmin, nil, ready)
	}()

	client := &http.Client{Timeout: wiringHTTPTimeout}
	waitForHealthy(t, client, baseURL, errCh, ready)

	// Seed a throwaway draft workshop through the real store (never a
	// literal/seeded id, AGENTS.md §8b) with a unique title/slug per run.
	origTitle := fmt.Sprintf("SEO Wiring Workshop %d", testdb.Unique())
	created, err := workshopsStore.Create(context.Background(), workshops.CreateInput{Title: origTitle})
	if err != nil {
		t.Fatalf("seed workshop: %v", err)
	}
	slug := created.Slug
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), wiringDBOpTimeout)
		defer cancel()
		_ = workshopsStore.Delete(ctx, created.ID)
	})

	adminCookie := &http.Cookie{Name: auth.SessionCookieName, Value: "seo-wiring-admin-token"}

	patchWorkshop := func(t *testing.T, id int64, body string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/admin/workshops/%d", baseURL, id), strings.NewReader(body))
		if err != nil {
			t.Fatalf("build PATCH request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(adminCookie)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("PATCH /admin/workshops/%d: %v", id, err)
		}
		defer resp.Body.Close()
		respBody, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PATCH /admin/workshops/%d: status=%d body=%s", id, resp.StatusCode, respBody)
		}
	}

	getBody := func(t *testing.T, path string) string {
		t.Helper()
		resp, err := client.Get(baseURL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("GET %s: read body: %v", path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: status=%d", path, resp.StatusCode)
		}
		return string(body)
	}

	// Publish the workshop -- the first mutation, before either cache has
	// ever been primed, so it has nothing to invalidate yet.
	patchWorkshop(t, created.ID, `{"status":"published"}`)

	// Prime the sitemap cache and confirm the workshop is there.
	sitemapBody := getBody(t, "/sitemap.xml")
	if !strings.Contains(sitemapBody, "/events/"+slug) {
		t.Fatalf("sitemap.xml missing published workshop %s right after publish:\n%s", slug, sitemapBody)
	}

	// Prime the per-path meta cache and confirm the original title rendered.
	detailPath := "/events/" + slug
	firstBody := getBody(t, detailPath)
	if !strings.Contains(firstBody, origTitle) {
		t.Fatalf("GET %s missing original title %q:\n%s", detailPath, origTitle, firstBody)
	}
	if got := atomic.LoadInt64(&bySlugCalls); got != 1 {
		t.Fatalf("WorkshopBySlug calls after first GET = %d, want 1", got)
	}

	// #0073 option 1 (the chosen, already-implemented shape: a syntactic
	// "workshop:"+slug cache key bounded by maxCacheEntries) pinned against
	// a REAL, DB-backed WorkshopSource: Renderer.resolve calls
	// WorkshopBySlug on every request to determine the cache key/status
	// BEFORE consulting the cache (internal/seo/seo.go's Render doc
	// comment: "a repeat request for a workshop-detail page no longer
	// skips that lookup on a cache hit"). So four more requests for the
	// SAME path within the TTL make four MORE calls -- five total, not one
	// -- which is the accepted tradeoff, not a defect: what the cache
	// bounds is unbounded key growth from distinct paths (the original
	// #0073 leak) and the re-substitution/escaping work, not this one
	// indexed read per request. A regression to option 2 (an in-memory
	// published-workshop map) would make this assertion fail differently
	// (far fewer calls than requests), which is exactly why this count is
	// worth pinning rather than leaving implicit.
	for i := 0; i < 4; i++ {
		body := getBody(t, detailPath)
		if !strings.Contains(body, origTitle) {
			t.Fatalf("GET %s (repeat %d) missing original title %q:\n%s", detailPath, i, origTitle, body)
		}
	}
	if got := atomic.LoadInt64(&bySlugCalls); got != 5 {
		t.Fatalf("WorkshopBySlug calls after 5 total GETs inside TTL = %d, want 5 (option 1: every request re-reads the store; only the substitution step is cached)", got)
	}

	// Mutate the title through AdminWorkshopsHandler over the real mux --
	// this is the call this whole test exists to prove reaches the SAME
	// *seo.Site the detail/sitemap routes above just read from.
	newTitle := origTitle + " (Updated)"
	patchWorkshop(t, created.ID, fmt.Sprintf(`{"title":%q}`, newTitle))

	updatedBody := getBody(t, detailPath)
	if strings.Contains(updatedBody, origTitle) && !strings.Contains(updatedBody, newTitle) {
		t.Fatalf("GET %s still serving the STALE title %q after a title PATCH -- the invalidator and the site the detail route reads from are not the same instance:\n%s", detailPath, origTitle, updatedBody)
	}
	if !strings.Contains(updatedBody, newTitle) {
		t.Fatalf("GET %s missing updated title %q after PATCH:\n%s", detailPath, newTitle, updatedBody)
	}
	if got := atomic.LoadInt64(&bySlugCalls); got != 6 {
		t.Fatalf("WorkshopBySlug calls after the post-mutation GET = %d, want 6 (5 above + 1 for this GET)", got)
	}

	// Cancel the workshop and confirm the sitemap -- the SECOND cache
	// Invalidate clears -- drops it too, through the same instance.
	patchWorkshop(t, created.ID, `{"status":"canceled"}`)
	sitemapAfterCancel := getBody(t, "/sitemap.xml")
	if strings.Contains(sitemapAfterCancel, "/events/"+slug) {
		t.Fatalf("sitemap.xml still lists canceled workshop %s -- sitemap cache was not invalidated by the same *seo.Site instance:\n%s", slug, sitemapAfterCancel)
	}
}

// countingWorkshopSource wraps a seo.WorkshopSource and counts calls to
// WorkshopBySlug, so a test can assert internal/seo's cache is actually
// being hit (not re-querying the store) across repeated requests inside the
// TTL, against a real store-backed adapter rather than seo_test.go's
// in-memory fakes.
type countingWorkshopSource struct {
	inner       seo.WorkshopSource
	bySlugCalls *int64
}

func (c countingWorkshopSource) WorkshopBySlug(slug string) (seo.Workshop, bool, error) {
	atomic.AddInt64(c.bySlugCalls, 1)
	return c.inner.WorkshopBySlug(slug)
}

func (c countingWorkshopSource) Workshops() ([]seo.Workshop, error) {
	return c.inner.Workshops()
}

// TestMountAndServe_CampaignArchiveMutationInvalidatesSharedSEOSite is
// #0319's binding proof, modelled directly on
// TestMountAndServe_WorkshopMutationInvalidatesSharedSEOSite above (#0054's
// Ruling 1, restated by #0319's review after a first pass shipped only a
// counting-fake proof inside internal/handlers -- see
// admin_campaign_archive_test.go's TestAdminCampaignArchive_Patch_InvalidatesSEOCaches,
// which is a real and separate test but proves only that Invalidate gets
// CALLED, never that the object it's called on is the one anything
// actually reads from). This test runs the real production
// wiring shape (buildSEOSite with the real campaignArchiveSEOSource adapter
// -> the SAME *seo.Site handed to both NewAdminCampaignArchiveHandler and
// mountAndServe) through a real HTTP listener, exactly as
// TestMountAndServe_WorkshopMutationInvalidatesSharedSEOSite does for
// workshops.
//
// How this test was confirmed to actually fail on broken wiring (not just
// pass on correct wiring, which proves nothing on its own): run once with
// adminCampaignArchiveH constructed with a nil invalidator (mirroring a
// literal nil at a call site, as admin_wiring_test.go and
// worker_wiring_test.go already pass for their own fixtures) -- the
// post-withhold GET /sitemap.xml below then still lists the withheld
// campaign's archive URL, and the test fails at that assertion. Run again
// with mountAndServe handed a SEPARATE *seo.Site (via buildSEOSite called a
// second time) instead of the one passed to NewAdminCampaignArchiveHandler
// -- the mutation invalidates a cache nothing reads from, and the same
// assertion fails the same way. Both were exercised against commit
// b575867 checked out into a throwaway detached worktree, never the shared
// tree; see issues/0319.md's Review notes for the transcript.
//
// Scope note, carried from #0054 and reaffirmed by #0319's review: this test
// rebuilds the production wiring shape BY HAND inside the test body --
// constructing its own site/adminCampaignArchiveH and calling mountAndServe
// directly -- rather than exercising servePostgres itself. It proves the
// seam works when the same *seo.Site is threaded to both call sites, but it
// does not pin servePostgres's own wiring: a future edit that reintroduced a
// literal nil or a second buildSEOSite call inside main.go's servePostgres
// would not be caught here. That gap is common to all three call sites
// (workshops, campaign archive, the send worker) and #0319's review tracked
// it as #0326 rather than reopening it here. Likewise, the send worker's own
// completion-path invalidation is proved at TestWorker_CompleteIfDone_InvalidatesArchiveCache
// (internal/mailing/worker_test.go), not here -- Worker.archiveCache is
// unexported and the worker cannot be driven from this package's wiring
// tests.
func TestMountAndServe_CampaignArchiveMutationInvalidatesSharedSEOSite(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping live DB integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), wiringDBConnectTimeout)
	defer cancel()

	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	registerWiringTest(t)
	t.Cleanup(func() {
		truncateAdminWiringTables(t, pool)
		pool.Close()
	})
	truncateAdminWiringTables(t, pool)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("close probe listener: %v", err)
	}

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	cfg := &config.Config{
		Port:             port,
		BaseURL:          baseURL,
		WebAuthnRPID:     "localhost",
		WebAuthnRPOrigin: baseURL,
	}

	store := auth.NewStore(pool)
	auditLogger := audit.New(pool)
	campaignsStore := mailing.NewCampaignStore(pool)

	// The production shape (#0319, mirroring #0054 for workshops): the SAME
	// *seo.Site is handed to AdminCampaignArchiveHandler as its invalidator
	// AND to mountAndServe below, with the real campaignArchiveSEOSource
	// adapter (not a fake) as the sitemap's archive data source. No
	// WorkshopSource is exercised by this test, so nil for that argument --
	// mirroring the workshop test's own nil for the archive argument.
	site, err := buildSEOSite(cfg, nil, campaignArchiveSEOSource{store: campaignsStore})
	if err != nil {
		t.Fatalf("build seo site: %v", err)
	}
	adminCampaignArchiveH := handlers.NewAdminCampaignArchiveHandler(campaignsStore, auditLogger, site)

	requireSession := middleware.RequireSession(store)
	requireAdmin := func(next http.Handler) http.Handler {
		return requireSession(middleware.RequireAdmin(next))
	}

	adminID := seedAdminWiringUser(t, pool, fmt.Sprintf("archive-seo-wiring-admin-%d@example.com", testdb.Unique()), true)
	seedAdminWiringSession(t, pool, adminID, "archive-seo-wiring-admin-token")

	errCh := make(chan error, 1)
	ready := make(chan struct{})
	go func() {
		errCh <- mountAndServe(cfg, pool,
			nil, nil, nil, nil, nil, nil, nil, nil, /* adminInterestsH: not exercised by this test */
			nil, /* adminSubscribersH: not exercised by this test */
			nil, /* adminImportsH: not exercised */
			nil, /* adminPendingH: not exercised by this test */
			nil, /* adminSuppressionsH: not exercised by this test */
			nil, /* adminDeliverabilityH: not exercised by this test */
			nil, /* adminCampaignsH: not exercised by this test */
			nil, /* adminCampaignAudienceH: not exercised by this test */
			nil, /* adminCampaignPreviewH: not exercised by this test */
			nil, /* adminCampaignPreflightH: not exercised by this test */
			nil, /* adminCampaignStatsH: not exercised by this test */
			adminCampaignArchiveH,
			nil,           /* adminWorkshopsH: not exercised by this test */
			nil,           /* adminMediaH: not exercised by this test */
			nil,           /* adminDashboardH: not exercised by this test */
			nil,           /* adminVersionH: not exercised by this test */
			nil,           /* adminCrtCommandsH: not exercised by this test */
			nil,           /* adminOutreachH: not exercised */
			nil, nil, nil, /* eventsH, meH, subscribeH: not exercised by this test */
			nil, nil, nil, nil, /* publicInterestsH, preferencesH, confirmH, unsubscribeH: not exercised by this test */
			nil, nil, nil, /* publicWorkshopsH, publicListStatsH, publicCrtSessionH: not exercised by this test */
			nil, /* publicArchiveH: not exercised by this test -- this test hits the sitemap route, not the JSON API */
			nil, /* sesNotifyH: not exercised by this test */
			nil, /* sesInboundH: not exercised by this test */
			nil, /* sendWorker: not exercised by this test */
			nil, /* outboxWorker: not exercised */
			nil, /* outreachPublisher: not exercised */
			nil, site,
			requireSession, requireAdmin, nil, ready)
	}()

	client := &http.Client{Timeout: wiringHTTPTimeout}
	waitForHealthy(t, client, baseURL, errCh, ready)

	// Seed a campaign already sent + published through the real store, then
	// force it to that state via SQL the same way
	// admin_campaign_archive_test.go's seedAdminArchiveCampaign does --
	// #0045's send worker is the only production path that reaches
	// 'sent'/'published' (via CompleteIfDone), and this test is at the
	// handler/wiring layer, not the worker's (that path is
	// TestWorker_CompleteIfDone_InvalidatesArchiveCache, per the scope note
	// above). Never a literal/seeded id (AGENTS.md §8b) -- a fresh row via
	// the real store, cleaned up in t.Cleanup.
	subject := fmt.Sprintf("SEO Wiring Archive Campaign %d", testdb.Unique())
	created, err := campaignsStore.Create(context.Background(), mailing.CampaignInput{
		Name: subject, Subject: subject, BodyMD: "body", AudienceMode: mailing.AudienceAll,
	})
	if err != nil {
		t.Fatalf("seed campaign: %v", err)
	}
	slug := created.Slug
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM email_campaigns WHERE id = $1`, created.ID)
	})
	if _, err := pool.Exec(context.Background(),
		`UPDATE email_campaigns SET status = $2, archive_status = $3, archived_at = now() WHERE id = $1`,
		created.ID, mailing.CampaignStatusSent, mailing.ArchiveStatusPublished,
	); err != nil {
		t.Fatalf("force campaign %d to sent/published: %v", created.ID, err)
	}

	getBody := func(t *testing.T, path string) string {
		t.Helper()
		resp, err := client.Get(baseURL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("GET %s: read body: %v", path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: status=%d", path, resp.StatusCode)
		}
		return string(body)
	}

	archiveURL := "/archive/" + slug

	// Prime the sitemap cache and confirm the published campaign is there.
	sitemapBody := getBody(t, "/sitemap.xml")
	if !strings.Contains(sitemapBody, archiveURL) {
		t.Fatalf("sitemap.xml missing published campaign %s right after seeding:\n%s", archiveURL, sitemapBody)
	}

	// #0519: the same *seo.Site now also injects server-rendered fallback
	// content into the archive detail/index pages' raw HTML -- prove the
	// published campaign's <h1>/subject/link are there before the withhold,
	// through the SAME real server this whole test already stands up.
	detailBody := getBody(t, archiveURL)
	if !strings.Contains(detailBody, "<h1") {
		t.Fatalf("GET %s missing <h1> before withhold:\n%s", archiveURL, detailBody)
	}
	if !strings.Contains(detailBody, subject) {
		t.Fatalf("GET %s missing campaign subject %q before withhold:\n%s", archiveURL, subject, detailBody)
	}
	indexBody := getBody(t, "/archive")
	if !strings.Contains(indexBody, `href="`+archiveURL+`"`) {
		t.Fatalf("GET /archive missing link to %s before withhold:\n%s", archiveURL, indexBody)
	}

	// Withhold it through AdminCampaignArchiveHandler over the real mux --
	// this is the call this whole test exists to prove reaches the SAME
	// *seo.Site the sitemap route above just read from.
	adminCookie := &http.Cookie{Name: auth.SessionCookieName, Value: "archive-seo-wiring-admin-token"}
	req, err := http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/admin/campaigns/%d/archive", baseURL, created.ID), strings.NewReader(`{"status":"withheld"}`))
	if err != nil {
		t.Fatalf("build PATCH request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(adminCookie)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("PATCH /admin/campaigns/%d/archive: %v", created.ID, err)
	}
	patchBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /admin/campaigns/%d/archive: status=%d body=%s", created.ID, resp.StatusCode, patchBody)
	}

	// #0319's criterion 4: the sitemap must reflect the withhold
	// IMMEDIATELY, well inside defaultCacheTTL (60s) -- not after it
	// expires. If the invalidator handed to AdminCampaignArchiveHandler is
	// not the SAME *seo.Site instance mountAndServe mounted at
	// GET /sitemap.xml, this GET keeps serving the stale, pre-withhold
	// sitemap and the assertion below fails.
	sitemapAfterWithhold := getBody(t, "/sitemap.xml")
	if strings.Contains(sitemapAfterWithhold, archiveURL) {
		t.Fatalf("sitemap.xml still lists withheld campaign %s -- the invalidator and the site the sitemap route reads from are not the same instance:\n%s", archiveURL, sitemapAfterWithhold)
	}

	// #0519: the fallback content must drop just as promptly. The detail
	// page's own <h1> is gone immediately without needing Invalidate at all
	// (resolve/archiveRouteMeta re-run on every request -- see
	// internal/seo/seo.go's resolve doc comment), and the index list drops
	// the entry via the SAME Invalidate call the sitemap assertion above
	// already proved reached this *seo.Site.
	detailAfterWithhold := getBody(t, archiveURL)
	if strings.Contains(detailAfterWithhold, "<h1") {
		t.Fatalf("GET %s still has an <h1> after withhold:\n%s", archiveURL, detailAfterWithhold)
	}
	if strings.Contains(detailAfterWithhold, subject) {
		t.Fatalf("GET %s still shows campaign subject %q after withhold:\n%s", archiveURL, subject, detailAfterWithhold)
	}
	indexAfterWithhold := getBody(t, "/archive")
	if strings.Contains(indexAfterWithhold, `href="`+archiveURL+`"`) {
		t.Fatalf("GET /archive still links to withheld campaign %s:\n%s", archiveURL, indexAfterWithhold)
	}
}

// seoWiringServer mounts the real mux with one shared *seo.Site handed to the
// listing and type handlers, the production shape, and returns its base URL, a
// client that does not follow redirects, and the store.
func seoWiringServer(t *testing.T) (string, *http.Client, *workshops.Store, *eventtypes.Store, *http.Cookie, func(path string, want int) string) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping live DB integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), wiringDBConnectTimeout)
	defer cancel()
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	registerWiringTest(t)
	t.Cleanup(func() {
		truncateAdminWiringTables(t, pool)
		pool.Close()
	})
	truncateAdminWiringTables(t, pool)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("close probe listener: %v", err)
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	cfg := &config.Config{Port: port, BaseURL: baseURL, WebAuthnRPID: "localhost", WebAuthnRPOrigin: baseURL}

	auditLogger := audit.New(pool)
	workshopsStore := workshops.NewStore(pool)
	typesStore := eventtypes.NewStore(pool)
	site, err := buildSEOSite(cfg, workshopSEOSource{store: workshopsStore}, nil)
	if err != nil {
		t.Fatalf("build seo site: %v", err)
	}
	adminWorkshopsH := handlers.NewAdminWorkshopsHandler(workshopsStore, site, mailing.NewCampaignStore(pool), auditLogger, cfg.BaseURL)
	adminEventTypesH := handlers.NewAdminEventTypesHandler(typesStore, auditLogger, site)
	adminVenuesH := handlers.NewAdminVenuesHandler(venues.NewStore(pool), auditLogger, site)

	requireSession := middleware.RequireSession(auth.NewStore(pool))
	requireAdmin := func(next http.Handler) http.Handler {
		return requireSession(middleware.RequireAdmin(next))
	}
	token := fmt.Sprintf("seo-events-token-%d", testdb.Unique())
	adminID := seedAdminWiringUser(t, pool, fmt.Sprintf("seo-events-admin-%d@example.com", testdb.Unique()), true)
	seedAdminWiringSession(t, pool, adminID, token)

	errCh := make(chan error, 1)
	ready := make(chan struct{})
	go func() {
		errCh <- mountAndServe(cfg, pool,
			nil, nil, nil, nil, nil, nil, adminEventTypesH, adminVenuesH,
			nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
			adminWorkshopsH,
			nil, nil, nil, nil, nil,
			nil, nil, nil,
			nil, nil, nil, nil,
			nil, nil, nil,
			nil, nil, nil, nil, nil, nil,
			nil, site,
			requireSession, requireAdmin, nil, ready)
	}()
	client := &http.Client{
		Timeout:       wiringHTTPTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	waitForHealthy(t, client, baseURL, errCh, ready)

	get := func(path string, want int) string {
		t.Helper()
		resp, err := client.Get(baseURL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("GET %s: read body: %v", path, err)
		}
		if resp.StatusCode != want {
			t.Fatalf("GET %s: status=%d, want %d", path, resp.StatusCode, want)
		}
		return string(body)
	}
	return baseURL, client, workshopsStore, typesStore, &http.Cookie{Name: auth.SessionCookieName, Value: token}, get
}

func adminPatch(t *testing.T, client *http.Client, cookie *http.Cookie, url, body string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPatch, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build PATCH: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("PATCH %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		t.Fatalf("PATCH %s: status=%d body=%s", url, resp.StatusCode, respBody)
	}
}

func TestMountAndServe_EventTypeRenameInvalidatesSharedSEOSite(t *testing.T) {
	baseURL, client, workshopsStore, typesStore, cookie, get := seoWiringServer(t)
	ctx := context.Background()

	et, err := typesStore.Create(ctx, fmt.Sprintf("zz-rename-%d", testdb.Unique()), "Zz Before", 900)
	if err != nil {
		t.Fatalf("seed type: %v", err)
	}
	created, err := workshopsStore.Create(ctx, workshops.CreateInput{Title: fmt.Sprintf("Rename %d", testdb.Unique()), EventTypeID: &et.ID})
	if err != nil {
		t.Fatalf("seed listing: %v", err)
	}
	t.Cleanup(func() {
		_ = workshopsStore.Delete(context.Background(), created.ID)
		_ = typesStore.Delete(context.Background(), et.ID)
	})
	adminPatch(t, client, cookie, fmt.Sprintf("%s/admin/workshops/%d", baseURL, created.ID), `{"status":"published"}`)

	// Primes the cache, so a stale render is what a missed invalidation shows.
	if body := get("/events", http.StatusOK); !strings.Contains(body, "Zz Before") {
		t.Fatalf("/events missing the type name before the rename:\n%s", body)
	}
	adminPatch(t, client, cookie, fmt.Sprintf("%s/admin/event-types/%d", baseURL, et.ID), `{"name":"Zz After"}`)
	body := get("/events", http.StatusOK)
	if !strings.Contains(body, "Zz After") || strings.Contains(body, "Zz Before") {
		t.Fatalf("/events did not pick up the rename:\n%s", body)
	}
}

// adminSend sends one admin request and returns the body, failing on any status
// other than want.
func adminSend(t *testing.T, client *http.Client, cookie *http.Cookie, method, url, body string, want int) []byte {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build %s: %v", method, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		t.Fatalf("%s %s: status=%d body=%s", method, url, resp.StatusCode, respBody)
	}
	return respBody
}

// TestVenueEditInvalidatesServerRenderedPage is #0617's criterion that a corrected
// address reaches the cached server-rendered pages.
func TestVenueEditInvalidatesServerRenderedPage(t *testing.T) {
	baseURL, client, workshopsStore, _, cookie, get := seoWiringServer(t)
	ctx := context.Background()

	var venue struct {
		ID int64 `json:"id"`
	}
	raw := adminSend(t, client, cookie, http.MethodPost, baseURL+"/admin/venues", `{"name":"Zz Venue","address":"1 Before St"}`, http.StatusCreated)
	if err := json.Unmarshal(raw, &venue); err != nil {
		t.Fatalf("decode venue: %v", err)
	}
	created, err := workshopsStore.Create(ctx, workshops.CreateInput{Title: fmt.Sprintf("Venue %d", testdb.Unique()), VenueID: &venue.ID})
	if err != nil {
		t.Fatalf("seed listing: %v", err)
	}
	t.Cleanup(func() {
		_ = workshopsStore.Delete(context.Background(), created.ID)
		adminSend(t, client, cookie, http.MethodDelete, fmt.Sprintf("%s/admin/venues/%d", baseURL, venue.ID), "", http.StatusOK)
	})
	adminPatch(t, client, cookie, fmt.Sprintf("%s/admin/workshops/%d", baseURL, created.ID), `{"status":"published"}`)

	path := "/events/" + created.Slug
	// Primes the cache, so a stale render is what a missed invalidation shows.
	if body := get(path, http.StatusOK); !strings.Contains(body, "1 Before St") {
		t.Fatalf("%s missing the address before the edit:\n%s", path, body)
	}
	adminPatch(t, client, cookie, fmt.Sprintf("%s/admin/venues/%d", baseURL, venue.ID), `{"address":"2 After St"}`)
	body := get(path, http.StatusOK)
	if !strings.Contains(body, "2 After St") || strings.Contains(body, "1 Before St") {
		t.Fatalf("%s did not pick up the edit:\n%s", path, body)
	}
}

// TestMountAndServe_AgentsRedirectsToDocsMCP pins #0735's main.go mount:
// /agents 301s to /docs/mcp through the real mux, keeping the query, and
// /docs/mcp serves its static fallback.
func TestMountAndServe_AgentsRedirectsToDocsMCP(t *testing.T) {
	baseURL, client, _, _, _, get := seoWiringServer(t)
	for path, want := range map[string]string{
		"/agents":           "/docs/mcp",
		"/agents/":          "/docs/mcp",
		"/agents?utm_src=x": "/docs/mcp?utm_src=x",
	} {
		resp, err := client.Get(baseURL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMovedPermanently || resp.Header.Get("Location") != want {
			t.Errorf("GET %s: status=%d Location=%q, want 301 to %q", path, resp.StatusCode, resp.Header.Get("Location"), want)
		}
	}
	body := get("/docs/mcp", http.StatusOK)
	for _, needle := range []string{"Use Open Circuit SF with AI agents", "https://www.opencircuitsf.com/mcp", "list_upcoming_events"} {
		if !strings.Contains(body, needle) {
			t.Errorf("/docs/mcp fallback missing %q", needle)
		}
	}
}

func TestMountAndServe_OldWorkshopURLsRedirectAndKeepUnfurl(t *testing.T) {
	baseURL, client, workshopsStore, _, cookie, get := seoWiringServer(t)
	ctx := context.Background()

	covered, err := workshopsStore.Create(ctx, workshops.CreateInput{Title: fmt.Sprintf("Covered %d", testdb.Unique())})
	if err != nil {
		t.Fatalf("seed covered listing: %v", err)
	}
	plain, err := workshopsStore.Create(ctx, workshops.CreateInput{Title: fmt.Sprintf("Plain %d", testdb.Unique())})
	if err != nil {
		t.Fatalf("seed plain listing: %v", err)
	}
	t.Cleanup(func() {
		_ = workshopsStore.Delete(context.Background(), covered.ID)
		_ = workshopsStore.Delete(context.Background(), plain.ID)
	})
	adminPatch(t, client, cookie, fmt.Sprintf("%s/admin/workshops/%d", baseURL, covered.ID), `{"status":"published","cover_image":"/media/cover.png"}`)
	adminPatch(t, client, cookie, fmt.Sprintf("%s/admin/workshops/%d", baseURL, plain.ID), `{"status":"published"}`)

	resp, err := client.Get(baseURL + "/workshops/" + covered.Slug + "?utm_source=x")
	if err != nil {
		t.Fatalf("GET old URL: %v", err)
	}
	resp.Body.Close()
	want := "/events/" + covered.Slug + "?utm_source=x"
	if resp.StatusCode != http.StatusMovedPermanently || resp.Header.Get("Location") != want {
		t.Fatalf("old URL: status=%d Location=%q, want 301 to %q", resp.StatusCode, resp.Header.Get("Location"), want)
	}

	body := get(want, http.StatusOK)
	for _, needle := range []string{
		`rel="canonical" href="` + baseURL + "/events/" + covered.Slug + `"`,
		`property="og:image" content="` + baseURL + `/media/cover.png"`,
	} {
		if !strings.Contains(body, needle) {
			t.Errorf("redirect target missing %q:\n%s", needle, body)
		}
	}

	get("/workshops/"+plain.Slug+"/og.png", http.StatusOK)
	get("/events/"+plain.Slug+"/og.png", http.StatusOK)
}

// TestMountAndServe_GuideRoutes (#0656): the guide pages are served by the
// real route table with their own server-rendered meta, their OG cards
// resolve, unknown guide slugs 404, and every other old /workshops slug
// still redirects.
func TestMountAndServe_GuideRoutes(t *testing.T) {
	baseURL, _, _, _, _, get := seoWiringServer(t)

	body := get("/workshops/programming-leds", http.StatusOK)
	for _, needle := range []string{
		`rel="canonical" href="` + baseURL + `/workshops/programming-leds"`,
		// No closing quote: with hand-made art embedded (#0709) the URL
		// carries a ?v=<hash> suffix, and without it ends at og.png.
		`property="og:image" content="` + baseURL + `/guides/programming-leds/og.png`,
	} {
		if !strings.Contains(body, needle) {
			t.Errorf("/workshops/programming-leds missing %q", needle)
		}
	}
	get("/guides", http.StatusOK)
	body = get("/guides/baud-rate", http.StatusOK)
	for _, needle := range []string{
		`rel="canonical" href="` + baseURL + `/guides/baud-rate"`,
		`property="og:title" content="Baud rate: why your serial monitor shows garbage"`,
	} {
		if !strings.Contains(body, needle) {
			t.Errorf("/guides/baud-rate missing %q", needle)
		}
	}
	get("/guides/nope", http.StatusNotFound)
	get("/guides/baud-rate/og.png", http.StatusOK)
	get("/guides/programming-leds/og.png", http.StatusOK)
	get("/guides/nope/og.png", http.StatusNotFound)
	get("/guides/baud-rate/thumb.jpg", http.StatusOK)
	get("/guides/programming-leds/thumb.jpg", http.StatusOK)
	get("/guides/nope/thumb.jpg", http.StatusNotFound)
	get("/workshops/solder-101", http.StatusMovedPermanently)
	sitemap := get("/sitemap.xml", http.StatusOK)
	for _, p := range []string{"/guides/baud-rate", "/workshops/programming-leds"} {
		if !strings.Contains(sitemap, "<loc>"+baseURL+p+"</loc>") {
			t.Errorf("sitemap missing %s", p)
		}
	}
}

// TestMountAndServe_PageMetaRoute proves #0711's GET /api/page-meta is
// mounted on the real mux and answers without a session.
func TestMountAndServe_PageMetaRoute(t *testing.T) {
	baseURL, _, _, _, _, get := seoWiringServer(t)
	body := get("/api/page-meta?path=/guides/baud-rate", http.StatusOK)
	var m struct {
		OGURL   string `json:"og_url"`
		OGImage string `json:"og_image"`
	}
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	if m.OGURL != baseURL+"/guides/baud-rate" {
		t.Errorf("og_url = %q", m.OGURL)
	}
	if !strings.Contains(m.OGImage, "/guides/baud-rate/og.png") {
		t.Errorf("og_image = %q", m.OGImage)
	}
	get("/api/page-meta", http.StatusBadRequest)
}

// TestMountAndServe_VersionRouteAndShellStamp: GET /api/version is mounted and
// reports the same build id the served shell's oc-build meta carries (#0715).
func TestMountAndServe_VersionRouteAndShellStamp(t *testing.T) {
	_, _, _, _, _, get := seoWiringServer(t)
	var v struct{ Build string }
	if err := json.Unmarshal([]byte(get("/api/version", http.StatusOK)), &v); err != nil {
		t.Fatalf("decode /api/version: %v", err)
	}
	if v.Build != buildID() {
		t.Errorf("build=%q, want %q", v.Build, buildID())
	}
	if body := get("/", http.StatusOK); !strings.Contains(body, `name="oc-build" content="`+buildID()+`"`) {
		t.Errorf("served shell lacks oc-build meta %q", buildID())
	}
}
