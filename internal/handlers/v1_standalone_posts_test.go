package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/apitokens"
	"github.com/brennanMKE/OpenCircuitSF/internal/audit"
	"github.com/brennanMKE/OpenCircuitSF/internal/guideposts"
	"github.com/brennanMKE/OpenCircuitSF/internal/mcpserver"
	"github.com/brennanMKE/OpenCircuitSF/internal/mcpserver/mcptest"
	"github.com/brennanMKE/OpenCircuitSF/internal/middleware"
	"github.com/brennanMKE/OpenCircuitSF/internal/outbox"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
)

// Standalone posts (#0738). ShortLinks is the fakeShortLinker; nothing here
// reaches a real platform or ShortLinks.

const spLink = "https://example.test/news"

func (e *v1GuidePostsEnv) createStandaloneV1(t *testing.T, body string) createGuidePostsOut {
	t.Helper()
	rec := e.call(t, http.MethodPost, "/api/v1/standalone-posts", e.write, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create standalone = %d %s", rec.Code, rec.Body)
	}
	return v1Decode[createGuidePostsOut](t, rec)
}

func TestV1CreateStandalonePosts(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())

	tracked := e.createStandaloneV1(t, `{"channels":["bluesky","mastodon"],"body":"News {link} #sanfrancisco","link":"`+spLink+`"}`)
	if len(tracked.Results) != 2 {
		t.Fatalf("results %+v", tracked.Results)
	}
	for _, r := range tracked.Results {
		p := r.Post
		if p == nil || p.Kind != guideposts.KindStandalone || !p.Tracked || p.ShortURL == nil || !strings.Contains(p.Body, *p.ShortURL) ||
			!strings.HasPrefix(p.CampaignSlug, "posts-") || r.LinkError != nil {
			t.Errorf("%s tracked: %+v", r.Channel, r)
		}
	}

	untracked := e.createStandaloneV1(t, `{"channels":["mastodon"],"body":"See {link}","link":"`+spLink+`","track_link":false,"scheduled_for":"`+inAnHour()+`"}`)
	if p := untracked.Results[0].Post; p == nil || p.Tracked || p.ShortURL != nil || p.Body != "See "+spLink || p.Status != "scheduled" || untracked.Results[0].ScheduleError != nil {
		t.Errorf("untracked: %+v", untracked.Results[0])
	}

	none := e.createStandaloneV1(t, `{"channels":["bluesky","mastodon"],"body":"Thanks, all! #sanfrancisco","campaign":"posts-thanks","scheduled_for":"`+inAnHour()+`"}`)
	for _, r := range none.Results {
		if r.Post == nil || r.Post.LinkURL != nil || r.Post.Status != "scheduled" || r.Post.CampaignSlug != "posts-thanks" {
			t.Errorf("%s no link: %+v", r.Channel, r)
		}
	}
	rows := v1AuditRows(t, e.pool, audit.ActionGuidePostCreated, e.writeTok.ID)
	if len(rows) != 5 {
		t.Fatalf("%d created rows, want 5", len(rows))
	}
	for _, r := range rows {
		if r.Metadata["kind"] != "standalone" || r.Metadata["body"] != nil || r.Metadata["link"] != nil {
			t.Errorf("audit metadata %+v", r.Metadata)
		}
	}
}

func TestV1CreateStandalonePostsValidation(t *testing.T) {
	e := newV1GuidePostsEnv(t, fakePosting{"mastodon": true})
	before := e.postCount(t)
	long := strings.Repeat("a", 290)
	for body, field := range map[string]string{
		`{"channels":["mastodon"],"body":""}`:                                            "body",
		`{"channels":["mastodon"],"body":"Hi","link":"ftp://example.test"}`:              "link",
		`{"channels":["mastodon"],"body":"Hi","track_link":true}`:                        "track_link",
		`{"channels":["mastodon"],"body":"Hi {link}"}`:                                   "body",
		`{"channels":["bluesky"],"body":"Hi"}`:                                           "channels.bluesky",
		`{"channels":["mastodon"],"body":"Hi","campaign":"Bad Slug"}`:                    "campaign",
		`{"channels":["mastodon"],"body":"` + long + ` {link}","link":"` + spLink + `"}`: "",
	} {
		rec := e.call(t, http.MethodPost, "/api/v1/standalone-posts", e.write, body)
		if field == "" {
			// 290 + a short link fits Mastodon's 500 but the same on
			// Bluesky would not; checked below.
			if rec.Code != http.StatusCreated {
				t.Errorf("%s = %d %s", body, rec.Code, rec.Body)
			}
			continue
		}
		e.wantFieldError(t, rec, field)
	}
	if n := e.postCount(t); n != before+1 {
		t.Errorf("%d posts created, want only the valid one", n-before)
	}
	e2 := newV1GuidePostsEnv(t, bothConnected())
	rec := e2.call(t, http.MethodPost, "/api/v1/standalone-posts", e2.write, `{"channels":["bluesky","mastodon"],"body":"`+long+` {link}","link":"`+spLink+`"}`)
	e2.wantFieldError(t, rec, "body.bluesky")
	if e2.postCount(t) != 0 {
		t.Error("an over-length create made posts")
	}
}

func TestV1StandaloneOpsRefuseGuidePost(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	g := e.createV1(t, "").Results[0].Post
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPatch, "/api/v1/standalone-posts/%d", `{"body":"x {link}"}`},
		{http.MethodPost, "/api/v1/standalone-posts/%d/schedule", `{"scheduled_at":"` + inAnHour() + `"}`},
		{http.MethodPost, "/api/v1/standalone-posts/%d/unschedule", ``},
		{http.MethodPost, "/api/v1/standalone-posts/%d/send", ``},
		{http.MethodDelete, "/api/v1/standalone-posts/%d", ``},
	} {
		rec := e.call(t, c.method, fmt.Sprintf(c.path, g.ID), e.write, c.body)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "standalone post") {
			t.Errorf("%s %s = %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
	if got, _ := e.h.store.Get(context.Background(), g.ID); got.Status != "draft" {
		t.Errorf("guide post changed: %+v", got)
	}
}

func TestV1GuideOpsRefuseStandalonePost(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	sp := e.createStandaloneV1(t, `{"channels":["mastodon"],"body":"Hello"}`).Results[0].Post
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPatch, "/api/v1/guide-posts/%d", `{"body":"x"}`},
		{http.MethodPost, "/api/v1/guide-posts/%d/schedule", `{"scheduled_at":"` + inAnHour() + `"}`},
		{http.MethodPost, "/api/v1/guide-posts/%d/unschedule", ``},
		{http.MethodPost, "/api/v1/guide-posts/%d/send", ``},
		{http.MethodPost, "/api/v1/guide-posts/%d/again", ``},
		{http.MethodDelete, "/api/v1/guide-posts/%d", ``},
	} {
		rec := e.call(t, c.method, fmt.Sprintf(c.path, sp.ID), e.write, c.body)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "guide post") {
			t.Errorf("%s %s = %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
	if got, _ := e.h.store.Get(context.Background(), sp.ID); got.Status != "draft" || got.Body != "Hello" {
		t.Errorf("standalone post changed: %+v", got)
	}
}

func TestV1ListGuidePostsExcludesStandalone(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	e.createV1(t, "")
	e.createStandaloneV1(t, `{"channels":["mastodon"],"body":"Hello"}`)
	rec := e.call(t, http.MethodGet, "/api/v1/guide-posts", e.read, "")
	l := v1Decode[api.List[guideposts.Post]](t, rec)
	if len(l.Items) != 2 {
		t.Fatalf("guide list has %d items", len(l.Items))
	}
	for _, p := range l.Items {
		if p.Kind != guideposts.KindGuide {
			t.Errorf("guide list holds %+v", p)
		}
	}
}

func TestV1ListStandalonePosts(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	e.createV1(t, "")
	e.createStandaloneV1(t, `{"channels":["bluesky","mastodon"],"body":"Hello"}`)
	e.createStandaloneV1(t, `{"channels":["mastodon"],"body":"Later","scheduled_for":"`+inAnHour()+`"}`)
	all := v1Decode[api.List[guideposts.Post]](t, e.call(t, http.MethodGet, "/api/v1/standalone-posts", e.read, ""))
	if len(all.Items) != 3 || all.Items[0].ID < all.Items[2].ID {
		t.Fatalf("list = %+v", all.Items)
	}
	for _, p := range all.Items {
		if p.Kind != guideposts.KindStandalone || !hasPacificOffset(p.CreatedAt) {
			t.Errorf("item %+v", p)
		}
	}
	sched := v1Decode[api.List[guideposts.Post]](t, e.call(t, http.MethodGet, "/api/v1/standalone-posts?status=scheduled&channel=mastodon", e.read, ""))
	if len(sched.Items) != 1 || sched.Items[0].Body != "Later" {
		t.Errorf("filtered = %+v", sched.Items)
	}
	e.wantFieldError(t, e.call(t, http.MethodGet, "/api/v1/standalone-posts?status=nope", e.read, ""), "status")
}

func TestV1DeleteStandalonePostDraftOnly(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	out := e.createStandaloneV1(t, `{"channels":["bluesky","mastodon"],"body":"Hello"}`)
	draft, other := out.Results[0].Post, out.Results[1].Post
	if rec := e.call(t, http.MethodPost, fmt.Sprintf("/api/v1/standalone-posts/%d/schedule", other.ID), e.write, `{"scheduled_at":"`+inAnHour()+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("schedule = %d %s", rec.Code, rec.Body)
	}
	if rec := e.call(t, http.MethodDelete, fmt.Sprintf("/api/v1/standalone-posts/%d", other.ID), e.write, ""); rec.Code != http.StatusConflict {
		t.Errorf("delete scheduled = %d %s", rec.Code, rec.Body)
	}
	if rec := e.call(t, http.MethodPost, fmt.Sprintf("/api/v1/standalone-posts/%d/unschedule", other.ID), e.write, ""); rec.Code != http.StatusOK {
		t.Errorf("unschedule = %d %s", rec.Code, rec.Body)
	}
	if rec := e.call(t, http.MethodDelete, fmt.Sprintf("/api/v1/standalone-posts/%d", draft.ID), e.write, ""); rec.Code != http.StatusOK {
		t.Errorf("delete draft = %d %s", rec.Code, rec.Body)
	}
	if _, err := e.h.store.Get(context.Background(), draft.ID); err == nil {
		t.Error("draft still there")
	}
	rec := e.call(t, http.MethodPost, fmt.Sprintf("/api/v1/standalone-posts/%d/send", other.ID), e.write, "")
	if rec.Code != http.StatusAccepted || v1Decode[guideposts.Post](t, rec).Status != "queued" {
		t.Errorf("send = %d %s", rec.Code, rec.Body)
	}
}

func TestV1StandaloneToolFlags(t *testing.T) {
	ops := map[string]api.Operation{}
	for _, op := range standalonePostOps(nil) {
		ops[op.Name] = op
	}
	if len(ops) != 7 {
		t.Fatalf("%d ops", len(ops))
	}
	for _, name := range []string{"create_standalone_posts", "update_standalone_post", "schedule_standalone_post", "send_standalone_post"} {
		if !strings.HasPrefix(ops[name].Describe(), "PUBLIC: ") {
			t.Errorf("%s: %q", name, ops[name].Describe())
		}
	}
	if !strings.HasPrefix(ops["delete_standalone_post"].Describe(), "DESTRUCTIVE: ") {
		t.Errorf("delete: %q", ops["delete_standalone_post"].Describe())
	}
	for name, op := range ops {
		if op.Idempotency != (name == "create_standalone_posts") {
			t.Errorf("%s Idempotency = %v", name, op.Idempotency)
		}
		want := apitokens.ScopeGuidePostsWrite
		if name == "list_standalone_posts" {
			want = apitokens.ScopeGuidePostsRead
		}
		if op.Scope != want {
			t.Errorf("%s scope %q", name, op.Scope)
		}
	}
}

func TestCreateStandalonePostsMCPIdempotency(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	mcpH := mcpserver.NewHandler(mcpserver.Deps{Registry: e.reg, Resolver: apitokens.NewStore(e.pool), Limiter: middleware.NewAPITokenRateLimiter()})
	cs := mcptest.Connect(t, mcpH, e.write)
	args := map[string]any{"channels": []string{"bluesky", "mastodon"}, "body": "Hello {link}", "link": spLink, mcpserver.IdempotencyKeyArg: "posts-0738-a"}
	first := mcptest.Call(t, cs, "create_standalone_posts", args)
	if first.IsError {
		t.Fatalf("first: %s", mcptest.Text(first))
	}
	second := mcptest.Call(t, cs, "create_standalone_posts", args)
	if second.IsError || mcptest.Text(first) != mcptest.Text(second) {
		t.Errorf("retry returned %s, want %s", mcptest.Text(second), mcptest.Text(first))
	}
	if rows := v1AuditRows(t, e.pool, audit.ActionGuidePostCreated, e.writeTok.ID); len(rows) != 2 {
		t.Errorf("%d created rows after a retried create, want 2", len(rows))
	}
	other := map[string]any{"channels": []string{"bluesky"}, "body": "Hello", mcpserver.IdempotencyKeyArg: "posts-0738-a"}
	if d := mcptest.ErrorOf(t, mcptest.Call(t, cs, "create_standalone_posts", other)); d.Code != api.CodeConflict {
		t.Errorf("same key, other arguments = %+v, want conflict", d)
	}
}

func TestAdminCreateStandalonePost(t *testing.T) {
	e := newGuidePostsEnv(t, true, fakePosting{"bluesky": true, "mastodon": true})
	code, b := e.do(t, http.MethodPost, "/admin/standalone-posts", `{"channel":"bluesky","body":"News {link}","link":"`+spLink+`"}`)
	if code != http.StatusCreated {
		t.Fatalf("create = %d %s", code, b)
	}
	tr := decodeOutreach[testGuidePostLink](t, b)
	if tr.Post.Kind != guideposts.KindStandalone || !tr.Post.Tracked || tr.Post.ShortURL == nil || tr.LinkError != nil {
		t.Errorf("tracked = %+v", tr)
	}
	if e.auditCount(t, audit.ActionGuidePostLinkCreated, tr.Post.ID) != 1 {
		t.Error("no link_created audit row")
	}
	code, b = e.do(t, http.MethodPost, "/admin/standalone-posts", `{"channel":"mastodon","body":"See","link":"`+spLink+`","track_link":false}`)
	if un := decodeOutreach[testGuidePostLink](t, b); code != http.StatusCreated || un.Post.Tracked || un.Post.Body != "See\n\n"+spLink {
		t.Errorf("untracked = %d %s", code, b)
	}
	if code, b := e.do(t, http.MethodPost, "/admin/standalone-posts", `{"channel":"mastodon","body":"Hi","link":"nope"}`); code != http.StatusUnprocessableEntity || !strings.Contains(string(b), "http or https") {
		t.Errorf("bad link = %d %s", code, b)
	}
	l := e.list(t)
	var kinds []string
	for _, p := range l.Posts {
		kinds = append(kinds, p.Kind)
	}
	if len(kinds) != 2 || kinds[0] != "standalone" {
		t.Errorf("list kinds %v", kinds)
	}
	var raw map[string]json.RawMessage
	_, lb := e.do(t, http.MethodGet, "/admin/guide-posts", "")
	_ = json.Unmarshal(lb, &raw)
	if !strings.HasPrefix(string(raw["suggested_standalone_campaign"]), `"posts-`) {
		t.Errorf("suggested_standalone_campaign = %s", raw["suggested_standalone_campaign"])
	}
}

func TestAdminScheduleUntrackedStandaloneSkipsMint(t *testing.T) {
	e := newGuidePostsEnv(t, false, fakePosting{"mastodon": true}) // ShortLinks off
	code, b := e.do(t, http.MethodPost, "/admin/standalone-posts", `{"channel":"mastodon","body":"Hello"}`)
	if code != http.StatusCreated {
		t.Fatalf("create = %d %s", code, b)
	}
	p := decodeOutreach[testGuidePostLink](t, b).Post
	code, b = e.do(t, http.MethodPost, fmt.Sprintf("/admin/guide-posts/%d/schedule", p.ID), `{"scheduled_at":"`+inAnHour()+`"}`)
	if code != http.StatusOK {
		t.Fatalf("schedule = %d %s", code, b)
	}
	if e.links.meCalls != 0 || len(e.links.links) != 0 {
		t.Errorf("ShortLinks called: %d Me, %d links", e.links.meCalls, len(e.links.links))
	}
}

func TestPostPerformanceStandaloneKind(t *testing.T) {
	e := newPostPerfEnv(t)
	e.seed(t)
	ctx := context.Background()
	gs := guideposts.NewStore(e.pool, outbox.NewStore(e.pool))
	sp, err := gs.CreateStandalone(ctx, "bluesky", "Thanks, Noisebridge!", "", false, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	e.guides.markPosted(t, sp.ID)
	if err := gs.RecordEngagement(ctx, sp.ID, time.Now(), outreach.Counts{Likes: 5}); err != nil {
		t.Fatal(err)
	}
	v, _ := e.get(t, "?kind=standalone", http.StatusOK)
	if len(v.Posts) != 1 || v.Posts[0].Kind != "standalone" || v.Posts[0].Title != "Thanks, Noisebridge!" || v.Posts[0].Likes != 5 || v.Posts[0].Slug != "" {
		t.Errorf("standalone = %+v", v.Posts)
	}
	all, _ := e.get(t, "", http.StatusOK)
	if all.ByKind["standalone"].Posts != 1 || !strings.HasPrefix(all.Summary, "3 posts (1 event, 1 guide, 1 standalone)") {
		t.Errorf("by_kind %+v, summary %q", all.ByKind, all.Summary)
	}
	if g, _ := e.get(t, "?kind=guide", http.StatusOK); len(g.Posts) != 1 || g.Posts[0].Kind != "guide" {
		t.Errorf("kind=guide = %+v", g.Posts)
	}
}

// fakeGuideWindow is a guidePostWindowReader.
type fakeGuideWindow struct {
	rows []outreach.PostDelta
	asOf *time.Time
}

func (f fakeGuideWindow) EngagementWindowPosts(context.Context, time.Time, time.Time) ([]outreach.PostDelta, *time.Time, error) {
	return f.rows, f.asOf, nil
}

func TestEngagementIncludesGuideAndStandalonePosts(t *testing.T) {
	posted := engNow.Add(-2 * time.Hour)
	older := engNow.Add(-3 * time.Hour)
	evAsOf, gAsOf := engNow.Add(-time.Hour), engNow.Add(-10*time.Minute)
	f := &fakeEngagementStore{win: outreach.EngagementWindow{
		Posts:    []outreach.PostDelta{{PostID: 1, Channel: "bluesky", Wave: "announce", WorkshopTitle: "Hack Night", Kind: "event", Title: "Hack Night", PostedAt: &older, Delta: outreach.Counts{Likes: 1}}},
		Mentions: map[string]int{"bluesky": 0, "mastodon": 0},
		DataAsOf: &evAsOf,
	}}
	g := fakeGuideWindow{asOf: &gAsOf, rows: []outreach.PostDelta{
		{PostID: 7, Channel: "mastodon", Kind: "standalone", Title: "Thanks, all!", PostedAt: &posted, Delta: outreach.Counts{Likes: 3, Reposts: 1}},
		{PostID: 8, Channel: "bluesky", Kind: "guide", Title: "Baud rate", PostedAt: &posted, Delta: outreach.Counts{Replies: 2}},
	}}
	h := api.Serve(engagementOperation(f, g, func() time.Time { return engNow }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/engagement", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code %d %s", rec.Code, rec.Body)
	}
	var resp engagementResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Posts) != 3 || resp.Posts[0].Kind != "standalone" || resp.Posts[0].Title != "Thanks, all!" || resp.Posts[0].Event != "" ||
		resp.Posts[1].Kind != "guide" || resp.Posts[2].Kind != "event" || resp.Posts[2].Event != "Hack Night" {
		t.Errorf("posts = %+v", resp.Posts)
	}
	if resp.Total != 7 || resp.Mastodon.Likes != 3 || resp.Bluesky.Replies != 2 || resp.Bluesky.Likes != 1 {
		t.Errorf("totals = %d %+v %+v", resp.Total, resp.Bluesky, resp.Mastodon)
	}
	if resp.DataAsOf == nil || *resp.DataAsOf != gAsOf.UTC().Format(time.RFC3339) {
		t.Errorf("data_as_of = %v", resp.DataAsOf)
	}
	if !strings.HasPrefix(resp.Summary, "7 new interactions") {
		t.Errorf("summary %q", resp.Summary)
	}
}

func TestV1CreateStandalonePostsSharesOnePostGroup(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	out := e.createStandaloneV1(t, `{"channels":["bluesky","mastodon"],"body":"Thanks, all!"}`)
	g0, g1 := postGroupOf(t, e.guidePostsEnv, out.Results[0].Post.ID), postGroupOf(t, e.guidePostsEnv, out.Results[1].Post.ID)
	if g0 == "" || g0 != g1 {
		t.Fatalf("groups %q %q", g0, g1)
	}
}

// withMediaDir gives the handler a temp media folder holding n.png, a PNG
// header (#0780).
func withMediaDir(t *testing.T, h *AdminGuidePostsHandler) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "n.png"), []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.SetMediaDir(func() string { return dir })
}

func TestV1CreateStandalonePostsWithImage(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	withMediaDir(t, e.h)
	out := e.createStandaloneV1(t, `{"channels":["bluesky","mastodon"],"body":"Look","image_path":"/media/n.png","image_alt":"A board"}`)
	for _, r := range out.Results {
		if r.Post == nil || r.Post.ImagePath == nil || *r.Post.ImagePath != "/media/n.png" || r.Post.ImageAlt == nil || *r.Post.ImageAlt != "A board" {
			t.Errorf("%s: %+v", r.Channel, r.Post)
		}
	}
	for _, r := range v1AuditRows(t, e.pool, audit.ActionGuidePostCreated, e.writeTok.ID) {
		if r.Metadata["image"] != true {
			t.Errorf("audit metadata %+v", r.Metadata)
		}
	}
}

func TestV1CreateStandalonePostsImageValidation(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	for body, field := range map[string]string{
		`{"channels":["bluesky"],"body":"Hi","image_path":"/media/n.png"}`:                    "image_alt",
		`{"channels":["bluesky"],"body":"Hi","image_path":"/assets/n.png","image_alt":"a"}`:   "image_path",
		`{"channels":["bluesky"],"body":"Hi","image_path":"/media/gone.png","image_alt":"a"}`: "image_path",
		`{"channels":["bluesky"],"body":"Hi","image_alt":"a"}`:                                "image_path",
	} {
		withMediaDir(t, e.h)
		e.wantFieldError(t, e.call(t, http.MethodPost, "/api/v1/standalone-posts", e.write, body), field)
	}
	e.h.SetMediaDir(nil)
	e.wantFieldError(t, e.call(t, http.MethodPost, "/api/v1/standalone-posts", e.write, `{"channels":["bluesky"],"body":"Hi","image_path":"/media/n.png","image_alt":"a"}`), "image_path")
	if n := e.postCount(t); n != 0 {
		t.Errorf("%d posts created, want 0", n)
	}
}

func TestV1UpdateStandalonePostImage(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	withMediaDir(t, e.h)
	p := e.createStandaloneV1(t, `{"channels":["bluesky"],"body":"Hi"}`).Results[0].Post
	path := fmt.Sprintf("/api/v1/standalone-posts/%d", p.ID)
	patch := func(body string) *httptest.ResponseRecorder { return e.call(t, http.MethodPatch, path, e.write, body) }

	rec := patch(`{"image_path":"/media/n.png","image_alt":"A board"}`)
	if got := v1Decode[guideposts.Post](t, rec); rec.Code != http.StatusOK || got.ImagePath == nil || *got.ImageAlt != "A board" {
		t.Fatalf("set = %d %s", rec.Code, rec.Body)
	}
	rec = patch(`{"body":"Hello","image_path":"/media/n.png","image_alt":"Another"}`)
	if got := v1Decode[guideposts.Post](t, rec); rec.Code != http.StatusOK || got.Body != "Hello" || *got.ImageAlt != "Another" {
		t.Fatalf("body + image = %d %s", rec.Code, rec.Body)
	}
	rec = patch(`{"clear_image":true}`)
	if got := v1Decode[guideposts.Post](t, rec); rec.Code != http.StatusOK || got.ImagePath != nil || got.ImageAlt != nil {
		t.Fatalf("clear = %d %s", rec.Code, rec.Body)
	}
	e.wantFieldError(t, patch(`{"clear_image":true,"image_path":"/media/n.png"}`), "clear_image")
	e.wantFieldError(t, patch(`{"hide_from_feed":true,"image_path":"/media/n.png","image_alt":"a"}`), "hide_from_feed")
	e.wantFieldError(t, patch(`{"image_alt":"a"}`), "image_path")

	store := e.h.store.(*guideposts.Store)
	if _, _, err := store.QueueNow(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.MarkRemotePosted(context.Background(), p.ID, "r", "u", time.Now()); err != nil {
		t.Fatal(err)
	}
	if rec := patch(`{"clear_image":true}`); rec.Code != http.StatusConflict {
		t.Errorf("posted = %d %s", rec.Code, rec.Body)
	}
}

func TestAdminStandalonePostImage(t *testing.T) {
	e := newGuidePostsEnv(t, true, fakePosting{"bluesky": true, "mastodon": true})
	withMediaDir(t, e.h)
	code, b := e.do(t, http.MethodPost, "/admin/standalone-posts", `{"channel":"bluesky","body":"Hi","image_path":"/media/n.png","image_alt":"A board"}`)
	cr := decodeOutreach[testGuidePostLink](t, b)
	if code != http.StatusCreated || cr.Post.ImagePath == nil || *cr.Post.ImageAlt != "A board" {
		t.Fatalf("create = %d %s", code, b)
	}
	path := fmt.Sprintf("/admin/guide-posts/%d", cr.Post.ID)
	code, b = e.do(t, http.MethodPatch, path, `{"clear_image":true}`)
	if got := decodeOutreach[guideposts.Post](t, b); code != http.StatusOK || got.ImagePath != nil {
		t.Errorf("clear = %d %s", code, b)
	}
	code, b = e.do(t, http.MethodPatch, path, `{"body":"Hello","image_path":"/media/n.png","image_alt":"B"}`)
	if got := decodeOutreach[guideposts.Post](t, b); code != http.StatusOK || got.Body != "Hello" || got.ImagePath == nil || *got.ImageAlt != "B" {
		t.Errorf("body + image = %d %s", code, b)
	}
	if code, b := e.do(t, http.MethodPatch, path, `{"image_path":"/assets/x.png","image_alt":"a"}`); code != http.StatusUnprocessableEntity {
		t.Errorf("bad path = %d %s", code, b)
	}
	if code, b := e.do(t, http.MethodPatch, path, `{"clear_image":true,"image_alt":"a"}`); code != http.StatusBadRequest {
		t.Errorf("clear with alt = %d %s", code, b)
	}
	if code, b := e.do(t, http.MethodPatch, path, `{}`); code != http.StatusBadRequest {
		t.Errorf("empty = %d %s", code, b)
	}
}
