package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/brennanMKE/OpenCircuitSF/internal/audit"
	"github.com/brennanMKE/OpenCircuitSF/internal/feed"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
	"github.com/brennanMKE/OpenCircuitSF/internal/testdb"
)

// Tests for #0750: on_feed / feed_url on the post lists, and hide_from_feed
// on the update routes. Rows are marked sent by id; no literal ids.

type feedRow struct {
	ID         int64   `json:"id"`
	Status     string  `json:"status"`
	FeedHidden bool    `json:"feed_hidden"`
	OnFeed     bool    `json:"on_feed"`
	FeedURL    *string `json:"feed_url"`
}

func markGuideSent(t *testing.T, e *v1GuidePostsEnv, ids ...int64) {
	t.Helper()
	for _, id := range ids {
		if _, err := e.pool.Exec(context.Background(),
			`UPDATE guide_posts SET status = 'posted', posted_at = now(), remote_id = $2, remote_url = $3 WHERE id = $1`,
			id, fmt.Sprintf("rid-%d", testdb.Unique()), fmt.Sprintf("https://social.example.test/%d", id)); err != nil {
			t.Fatal(err)
		}
	}
}

func withFeedLookup(e *v1GuidePostsEnv) {
	e.h.SetFeedPlacements(feed.NewStore(e.pool, e.h.baseURL))
}

// listRows reads a v1 list and indexes its rows by id.
func listRows(t *testing.T, e *v1GuidePostsEnv, path string) map[int64]feedRow {
	t.Helper()
	rec := e.call(t, http.MethodGet, path, e.write, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list %s = %d %s", path, rec.Code, rec.Body)
	}
	out := map[int64]feedRow{}
	for _, r := range v1Decode[struct {
		Items []feedRow `json:"items"`
	}](t, rec).Items {
		out[r.ID] = r
	}
	return out
}

func sentPair(t *testing.T, e *v1GuidePostsEnv) (int64, int64) {
	t.Helper()
	out := e.createV1(t, "")
	a, b := out.Results[0].Post.ID, out.Results[1].Post.ID
	markGuideSent(t, e, a, b)
	return a, b
}

func TestV1ListGuidePostsReportsOnFeed(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	withFeedLookup(e)
	a, b := sentPair(t, e)
	draft := e.createV1(t, "").Results[0].Post.ID
	rows := listRows(t, e, "/api/v1/guide-posts?slug="+e.slug+"&limit=100")
	ra, rb := rows[a], rows[b]
	if !ra.OnFeed || !rb.OnFeed || ra.FeedURL == nil || rb.FeedURL == nil || *ra.FeedURL != *rb.FeedURL {
		t.Fatalf("sent rows: %+v %+v", ra, rb)
	}
	if !strings.HasPrefix(*ra.FeedURL, "https://site.example.test/feed#"+e.slug+"-") {
		t.Errorf("feed_url %s", *ra.FeedURL)
	}
	if d, ok := rows[draft]; !ok || d.OnFeed || d.FeedURL != nil {
		t.Errorf("draft row: %+v (found %v)", d, ok)
	}
}

func TestV1UpdateGuidePostHideFromFeed(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	withFeedLookup(e)
	a, b := sentPair(t, e)
	path := fmt.Sprintf("/api/v1/guide-posts/%d", a)
	listPath := "/api/v1/guide-posts?slug=" + e.slug + "&limit=100"

	rec := e.call(t, http.MethodPatch, path, e.write, `{"hide_from_feed":true}`)
	if rec.Code != http.StatusOK || !v1Decode[feedRow](t, rec).FeedHidden {
		t.Fatalf("hide = %d %s", rec.Code, rec.Body)
	}
	rows := listRows(t, e, listPath)
	if rows[a].OnFeed || rows[b].OnFeed || !rows[b].FeedHidden {
		t.Fatalf("after hide: %+v %+v", rows[a], rows[b])
	}
	audits := v1AuditRows(t, e.pool, audit.ActionGuidePostUpdated, e.writeTok.ID)
	if len(audits) != 1 || audits[0].Metadata["feed_hidden"] != true || audits[0].Metadata["rows"] != float64(2) {
		t.Fatalf("audit rows %+v", audits)
	}

	if rec := e.call(t, http.MethodPatch, path, e.write, `{"hide_from_feed":false}`); rec.Code != http.StatusOK {
		t.Fatalf("show = %d %s", rec.Code, rec.Body)
	}
	if rows := listRows(t, e, listPath); !rows[a].OnFeed || !rows[b].OnFeed {
		t.Fatalf("after show: %+v %+v", rows[a], rows[b])
	}

	e.wantFieldError(t, e.call(t, http.MethodPatch, path, e.write, `{"hide_from_feed":true,"body":"x"}`), "hide_from_feed")
	if rec := e.call(t, http.MethodPatch, path, e.read, `{"hide_from_feed":true}`); rec.Code != http.StatusForbidden {
		t.Errorf("read key = %d", rec.Code)
	}
}

func TestV1StandaloneHideFromFeed(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	withFeedLookup(e)
	out := e.createStandaloneV1(t, `{"channels":["bluesky","mastodon"],"body":"News {link}","link":"`+spLink+`"}`)
	a, b := out.Results[0].Post.ID, out.Results[1].Post.ID
	markGuideSent(t, e, a, b)
	listPath := "/api/v1/standalone-posts?limit=100"
	if rows := listRows(t, e, listPath); !rows[a].OnFeed || rows[a].FeedURL == nil {
		t.Fatalf("standalone not on feed: %+v", rows[a])
	}
	if rec := e.call(t, http.MethodPatch, fmt.Sprintf("/api/v1/standalone-posts/%d", a), e.write, `{"hide_from_feed":true}`); rec.Code != http.StatusOK {
		t.Fatalf("hide = %d %s", rec.Code, rec.Body)
	}
	if rows := listRows(t, e, listPath); rows[a].OnFeed || rows[b].OnFeed {
		t.Fatalf("after hide: %+v %+v", rows[a], rows[b])
	}
	g, _ := sentPair(t, e)
	if rec := e.call(t, http.MethodPatch, fmt.Sprintf("/api/v1/standalone-posts/%d", g), e.write, `{"hide_from_feed":true}`); rec.Code != http.StatusNotFound {
		t.Errorf("guide post on standalone op = %d", rec.Code)
	}
}

func TestV1UpdateGuidePostHideInvalidates(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	n := 0
	e.h.SetFeedChanged(func() { n++ })
	a, _ := sentPair(t, e)
	path := fmt.Sprintf("/api/v1/guide-posts/%d", a)
	if rec := e.call(t, http.MethodPatch, path, e.write, `{"hide_from_feed":true}`); rec.Code != http.StatusOK {
		t.Fatalf("hide = %d", rec.Code)
	}
	if n != 1 {
		t.Fatalf("invalidations = %d, want 1", n)
	}
	e.call(t, http.MethodPatch, path, e.write, `{"hide_from_feed":true,"body":"x"}`)
	if n != 1 {
		t.Fatalf("refused hide invalidated: %d", n)
	}
}

func TestAdminGuidePostsPatchHideFromFeed(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	withFeedLookup(e)
	a, b := sentPair(t, e)
	path := fmt.Sprintf("/admin/guide-posts/%d", a)
	if code, body := e.do(t, http.MethodPatch, path, `{"hide_from_feed":true}`); code != http.StatusOK {
		t.Fatalf("admin hide = %d %s", code, body)
	}
	code, body := e.do(t, http.MethodGet, "/admin/guide-posts", "")
	if code != http.StatusOK {
		t.Fatalf("list = %d", code)
	}
	rows := map[int64]feedRow{}
	for _, r := range decodeOutreach[struct {
		Posts []feedRow `json:"posts"`
	}](t, body).Posts {
		rows[r.ID] = r
	}
	if !rows[a].FeedHidden || !rows[b].FeedHidden || rows[a].OnFeed || rows[a].FeedURL != nil {
		t.Fatalf("after hide: %+v %+v", rows[a], rows[b])
	}
	e.do(t, http.MethodPatch, path, `{"hide_from_feed":false}`)
	_, body = e.do(t, http.MethodGet, "/admin/guide-posts", "")
	for _, r := range decodeOutreach[struct {
		Posts []feedRow `json:"posts"`
	}](t, body).Posts {
		if r.ID == a && (!r.OnFeed || r.FeedURL == nil) {
			t.Fatalf("after show: %+v", r)
		}
	}
	if code, _ := e.do(t, http.MethodPatch, path, `{}`); code != http.StatusBadRequest {
		t.Errorf("empty patch = %d", code)
	}
}

// sentAnnounce starts outreach on a published event with announce posts on
// Bluesky and Mastodon marked sent.
func sentAnnounce(t *testing.T, e *v1OutreachWriteEnv) (int64, int64, int64) {
	t.Helper()
	w := e.published(t)
	o := e.start(t, w).Outreach
	st := outreach.NewStore(e.pool)
	ids := []int64{}
	for _, ch := range []string{"bluesky", "mastodon"} {
		p, err := st.CreatePost(context.Background(), o.ID, ch, "announce", "hello "+ch, "fp")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(context.Background(),
			`UPDATE outreach_posts SET status = 'posted', posted_at = now(), remote_id = $2, remote_url = $3 WHERE id = $1`,
			p.ID, fmt.Sprintf("rid-%d", testdb.Unique()), fmt.Sprintf("https://social.example.test/o%d", p.ID)); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	return w.ID, ids[0], ids[1]
}

func outreachFeedRows(t *testing.T, b []byte) map[int64]feedRow {
	t.Helper()
	out := map[int64]feedRow{}
	for _, r := range decodeOutreach[struct {
		Posts []feedRow `json:"posts"`
	}](t, b).Posts {
		out[r.ID] = r
	}
	return out
}

func TestV1OutreachHideFromFeed(t *testing.T) {
	e := newV1OutreachWriteEnv(t)
	e.h.SetFeedPlacements(feed.NewStore(e.pool, e.h.baseURL))
	wid, bsky, masto := sentAnnounce(t, e)
	panel := fmt.Sprintf("/api/v1/events/%d/outreach", wid)
	rows := outreachFeedRows(t, e.v1(t, http.MethodGet, panel, e.write, "", http.StatusOK))
	if !rows[bsky].OnFeed || rows[bsky].FeedURL == nil || !strings.Contains(*rows[bsky].FeedURL, "/feed#") {
		t.Fatalf("panel before hide: %+v", rows[bsky])
	}
	path := fmt.Sprintf("/api/v1/outreach-posts/%d", bsky)
	e.v1(t, http.MethodPatch, path, e.write, `{"hide_from_feed":true}`, http.StatusOK)
	rows = outreachFeedRows(t, e.v1(t, http.MethodGet, panel, e.write, "", http.StatusOK))
	for _, id := range []int64{bsky, masto} {
		if !rows[id].FeedHidden || rows[id].OnFeed {
			t.Errorf("post %d after hide: %+v", id, rows[id])
		}
	}
	e.assertTokenAudit(t, audit.ActionOutreachPostUpdated, 1)
	e.v1(t, http.MethodPatch, path, e.write, `{"hide_from_feed":false,"body":"x"}`, http.StatusBadRequest)
}

func TestOutreachTimelineReportsOnFeed(t *testing.T) {
	e := newV1OutreachWriteEnv(t)
	e.h.SetFeedPlacements(feed.NewStore(e.pool, e.h.baseURL))
	wid, bsky, _ := sentAnnounce(t, e)
	_, b := e.timeline(t)
	tl := decodeOutreach[struct {
		Events []struct {
			Workshop struct {
				ID int64 `json:"id"`
			} `json:"workshop"`
			Posts []feedRow `json:"posts"`
		} `json:"events"`
	}](t, b)
	for _, ev := range tl.Events {
		if ev.Workshop.ID != wid {
			continue
		}
		for _, p := range ev.Posts {
			if p.ID == bsky {
				if !p.OnFeed || p.FeedURL == nil {
					t.Fatalf("timeline post: %+v", p)
				}
				return
			}
		}
	}
	t.Fatal("timeline missing the event's post")
}

func TestFeedPublicEffects(t *testing.T) {
	ops := guideOperations("https://site.example.test", nil)
	ops = append(ops, outreachWriteOperations(nil)...)
	ops = append(ops, outreachPublishOperations(nil)...)
	effects := map[string]string{}
	for _, op := range ops {
		effects[op.Name] = op.PublicEffect
	}
	for _, name := range []string{"send_guide_post", "send_standalone_post", "send_outreach_post", "schedule_outreach_wave"} {
		if !strings.Contains(effects[name], "website's Feed") {
			t.Errorf("%s PublicEffect %q does not mention the website's Feed", name, effects[name])
		}
	}
	if effects["update_outreach_post"] == "" {
		t.Error("update_outreach_post has no PublicEffect")
	}
}
