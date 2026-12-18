package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/feed"
	"github.com/brennanMKE/OpenCircuitSF/internal/publicapi"
)

type feedCall struct {
	before *feed.Cursor
	limit  int
	kind   feed.Kind
}

// fakeFeedSource holds items newest first and pages them by id.
type fakeFeedSource struct {
	items []feed.Item
	err   error
	calls []feedCall
}

func (f *fakeFeedSource) List(_ context.Context, before *feed.Cursor, limit int, kind feed.Kind) ([]feed.Item, error) {
	f.calls = append(f.calls, feedCall{before, limit, kind})
	if f.err != nil {
		return nil, f.err
	}
	var all []feed.Item
	for _, it := range f.items {
		if kind == "" || it.Kind == kind {
			all = append(all, it)
		}
	}
	if before != nil {
		for i, it := range all {
			if it.ID == before.ID {
				all = all[i+1:]
				break
			}
		}
	}
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

func feedItems(n int, kind feed.Kind) []feed.Item {
	pt, _ := time.LoadLocation("America/Los_Angeles")
	base := time.Date(2026, 11, 20, 12, 0, 0, 0, pt)
	var out []feed.Item
	for i := 0; i < n; i++ {
		out = append(out, feed.Item{
			ID: fmt.Sprintf("p%d", i), Kind: kind, PostedAt: base.Add(-time.Duration(i) * time.Hour),
			Text: "post", Hashtags: []string{},
			Link: &feed.Link{URL: pubV1Base + "/events/x", Title: "X"},
		})
	}
	return out
}

func feedREST(t *testing.T, src *fakeFeedSource) *httptest.Server {
	t.Helper()
	reg := BuildPublicRegistry(PublicDeps{Feed: src, BaseURL: pubV1Base, Version: "t"})
	srv := httptest.NewServer(publicapi.NewHTTPRouter(reg, pubV1Base, nil))
	t.Cleanup(srv.Close)
	return srv
}

func feedGet(t *testing.T, srv *httptest.Server, query string) (int, http.Header, []byte) {
	t.Helper()
	resp, err := srv.Client().Get(srv.URL + publicapi.Prefix + "feed" + query)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b
}

func pageThrough(t *testing.T, n, limit int) (pages []int, ids []string) {
	t.Helper()
	srv := feedREST(t, &fakeFeedSource{items: feedItems(n, feed.KindEvent)})
	q := fmt.Sprintf("?limit=%d", limit)
	for i := 0; i < 10; i++ {
		code, _, b := feedGet(t, srv, q)
		if code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", q, code, b)
		}
		var out PublicFeedList
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		pages = append(pages, len(out.Posts))
		for _, p := range out.Posts {
			ids = append(ids, p.ID)
		}
		if out.NextCursor == nil {
			if !strings.Contains(string(b), `"next_cursor":null`) {
				t.Errorf("last page next_cursor not JSON null: %s", b)
			}
			return
		}
		q = fmt.Sprintf("?limit=%d&before=%s", limit, url.QueryEscape(*out.NextCursor))
	}
	t.Fatal("never reached a null next_cursor")
	return
}

func TestListFeedPostsPagesThroughCursor(t *testing.T) {
	pages, ids := pageThrough(t, 5, 2)
	if fmt.Sprint(pages) != "[2 2 1]" || strings.Join(ids, ",") != "p0,p1,p2,p3,p4" {
		t.Errorf("pages = %v ids = %v", pages, ids)
	}
	// A full final page ends the walk; no empty third page.
	if pages, _ := pageThrough(t, 4, 2); fmt.Sprint(pages) != "[2 2]" {
		t.Errorf("pages = %v, want [2 2]", pages)
	}
}

func TestListFeedPostsKindFilter(t *testing.T) {
	src := &fakeFeedSource{items: append(feedItems(2, feed.KindEvent), feed.Item{ID: "g1", Kind: feed.KindGuide, Hashtags: []string{}})}
	srv := feedREST(t, src)
	code, _, b := feedGet(t, srv, "?kind=guide")
	if code != http.StatusOK {
		t.Fatalf("kind=guide = %d %s", code, b)
	}
	var out PublicFeedList
	_ = json.Unmarshal(b, &out)
	if len(out.Posts) != 1 || out.Posts[0].ID != "g1" || out.Posts[0].Kind != "guide" {
		t.Errorf("posts = %+v", out.Posts)
	}
	if src.calls[0].kind != feed.KindGuide {
		t.Errorf("source kind = %q", src.calls[0].kind)
	}
	code, _, b = feedGet(t, srv, "?kind=video")
	if code != http.StatusBadRequest || !strings.Contains(string(b), "kind") {
		t.Errorf("kind=video = %d %s, want 400 naming kind", code, b)
	}
	src.calls = nil
	if code, _, b := feedGet(t, srv, ""); code != http.StatusOK || src.calls[0].kind != "" {
		t.Errorf("no kind = %d %s, source kind %q", code, b, src.calls[0].kind)
	}
}

func TestListFeedPostsBadCursorIs400(t *testing.T) {
	src := &fakeFeedSource{items: feedItems(3, feed.KindEvent)}
	code, _, b := feedGet(t, feedREST(t, src), "?before=not-a-cursor")
	if code != http.StatusBadRequest || !strings.Contains(string(b), "before") {
		t.Errorf("bad cursor = %d %s, want 400 naming before", code, b)
	}
	if len(src.calls) != 0 {
		t.Errorf("source called %d times", len(src.calls))
	}
}

func TestListFeedPostsSourceErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{{feed.ErrBadKind, http.StatusBadRequest}, {feed.ErrBadCursor, http.StatusBadRequest}, {errors.New("boom"), http.StatusInternalServerError}} {
		code, _, b := feedGet(t, feedREST(t, &fakeFeedSource{err: tc.err}), "")
		if code != tc.want {
			t.Errorf("%v: %d %s, want %d", tc.err, code, b, tc.want)
		}
	}
}

func collectKeys(v any, into map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			into[k] = true
			collectKeys(e, into)
		}
	case []any:
		for _, e := range x {
			collectKeys(e, into)
		}
	}
}

func TestListFeedPostsJSONHasNoPrivateFields(t *testing.T) {
	it := feedItems(1, feed.KindEvent)[0]
	bsky := "https://bsky.app/profile/x/post/1"
	it.Channels = []feed.Channel{{Name: "bluesky", Label: "Bluesky", URL: &bsky}, {Name: "discord", Label: "Discord"}}
	code, hdr, b := feedGet(t, feedREST(t, &fakeFeedSource{items: []feed.Item{it}}), "")
	if code != http.StatusOK {
		t.Fatalf("GET = %d %s", code, b)
	}
	var doc any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	collectKeys(doc, keys)
	allowed := map[string]bool{}
	for _, k := range strings.Fields("posts next_cursor id kind posted_at text hashtags url link title image_url image_alt image alt channels name label") {
		allowed[k] = true
	}
	for k := range keys {
		if !allowed[k] {
			t.Errorf("unexpected key %q", k)
		}
	}
	post := doc.(map[string]any)["posts"].([]any)[0].(map[string]any)
	if post["url"] != pubV1Base+"/feed#"+it.ID {
		t.Errorf("url = %v", post["url"])
	}
	link := post["link"].(map[string]any)
	for _, k := range []string{"image_url", "image_alt"} {
		if v, ok := link[k]; !ok || v != nil {
			t.Errorf("link[%s] = %v (present %v), want null", k, v, ok)
		}
	}
	chans := post["channels"].([]any)
	if u, ok := chans[1].(map[string]any)["url"]; !ok || u != nil {
		t.Errorf("discord url = %v, want null", u)
	}
	if s, _ := post["posted_at"].(string); !strings.HasSuffix(s, "-08:00") && !strings.HasSuffix(s, "-07:00") {
		t.Errorf("posted_at = %q, want a Pacific offset", s)
	}
	if cc := hdr.Get("Cache-Control"); cc != "public, max-age=60" {
		t.Errorf("Cache-Control = %q", cc)
	}
}

// #0780: a note's picture is image {url, alt}; without one, image is null.
func TestListFeedPostsNoteImage(t *testing.T) {
	items := feedItems(2, feed.KindNote)
	items[0].Image = &feed.Image{URL: pubV1Base + "/media/n.png", Alt: "A board"}
	code, _, b := feedGet(t, feedREST(t, &fakeFeedSource{items: items}), "")
	if code != http.StatusOK {
		t.Fatalf("GET = %d %s", code, b)
	}
	var doc struct {
		Posts []map[string]any `json:"posts"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Posts) != 2 {
		t.Fatalf("posts = %d", len(doc.Posts))
	}
	img, _ := doc.Posts[0]["image"].(map[string]any)
	if img["url"] != pubV1Base+"/media/n.png" || img["alt"] != "A board" {
		t.Errorf("image = %v", doc.Posts[0]["image"])
	}
	if v, ok := doc.Posts[1]["image"]; !ok || v != nil {
		t.Errorf("image = %v (present %v), want null", v, ok)
	}
}

func TestListFeedPostsCacheInvalidates(t *testing.T) {
	src := &fakeFeedSource{items: feedItems(1, feed.KindEvent)}
	reg := BuildPublicRegistry(PublicDeps{Feed: src, BaseURL: pubV1Base, Version: "t"})
	for i := 0; i < 2; i++ {
		if _, err := pubV1Call(t, reg, "list_feed_posts", `{}`); err != nil {
			t.Fatal(err)
		}
	}
	if len(src.calls) != 1 {
		t.Fatalf("source calls = %d, want 1 (cached)", len(src.calls))
	}
	reg.Invalidate()
	if _, err := pubV1Call(t, reg, "list_feed_posts", `{}`); err != nil {
		t.Fatal(err)
	}
	if len(src.calls) != 2 {
		t.Errorf("source calls after Invalidate = %d, want 2", len(src.calls))
	}
}

func TestListFeedPostsNilFeedIsEmpty(t *testing.T) {
	reg := BuildPublicRegistry(PublicDeps{BaseURL: pubV1Base, Version: "t"})
	srv := httptest.NewServer(publicapi.NewHTTPRouter(reg, pubV1Base, nil))
	defer srv.Close()
	code, _, b := feedGet(t, srv, "")
	if code != http.StatusOK || strings.TrimSpace(string(b)) != `{"posts":[],"next_cursor":null}` {
		t.Errorf("GET = %d %s", code, b)
	}
}
