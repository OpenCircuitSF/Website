package seo

import (
	"encoding/xml"
	"errors"
	"html"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/feed"
)

// #0747: the /feed fallback HTML, its route meta, and SetPostsFeed reaching
// the renderer and the sitemap.

func noteItem() feed.Item {
	return feed.Item{
		ID:       "nt-def456",
		Kind:     feed.KindNote,
		PostedAt: time.Date(2026, 11, 18, 20, 0, 0, 0, time.UTC),
		Text:     "Thanks for coming out.",
		Channels: []feed.Channel{{Name: "bluesky", Label: "Bluesky", URL: strp("https://bsky.app/profile/x/post/9")}},
	}
}

func feedRenderer(src PostsSource) *Renderer {
	r := NewRenderer([]byte(testTemplate), testBaseURL, nil, nil)
	if src != nil {
		r.setPostsSource(src)
	}
	return r
}

func TestFeedIndexFallbackRendersFirstPage(t *testing.T) {
	ev, nt := eventItem(), noteItem()
	src := &fakePostsSource{items: []feed.Item{ev, nt}}
	body := string(feedRenderer(src).Render("/feed"))

	wants := []string{
		"<h1>The Feed</h1>",
		`id="` + ev.ID + `"`,
		`id="` + nt.ID + `"`,
		`href="` + ev.Link.URL + `"`,
		`<a href="https://bsky.app/profile/x/post/1" rel="noopener noreferrer">Bluesky</a> · <a href="https://mastodon.social/@x/2" rel="noopener noreferrer">Mastodon</a>`,
		`<a href="/feed.xml">feed.xml</a>`,
		"Fri, Nov 20, 2026, 9:30 AM",
		"[event]",
		"[note]",
	}
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("/feed fallback lacks %q:\n%s", w, body)
		}
	}
	if strings.Contains(body, "discord.com") {
		t.Errorf("/feed fallback links a channel without a public URL:\n%s", body)
	}
	if strings.Contains(body, feedEmpty) {
		t.Errorf("/feed fallback shows the empty state with posts present")
	}
	if src.gotBefore != nil || src.gotLimit != feedPageSize || src.gotKind != "" {
		t.Errorf("List(before=%v, limit=%d, kind=%q), want (nil, %d, \"\")", src.gotBefore, src.gotLimit, src.gotKind, feedPageSize)
	}
}

func TestFeedIndexFallbackEmptyWithoutSource(t *testing.T) {
	body := string(feedRenderer(nil).Render("/feed"))
	for _, w := range []string{feedEmpty, html.EscapeString(feedLede)} {
		if !strings.Contains(body, w) {
			t.Errorf("/feed fallback without a source lacks %q:\n%s", w, body)
		}
	}
}

func TestFeedIndexFallbackSourceErrorIsNotCached(t *testing.T) {
	src := &fakePostsSource{err: errors.New("boom")}
	r := feedRenderer(src)
	if body := string(r.Render("/feed")); !strings.Contains(body, feedEmpty) {
		t.Errorf("/feed fallback on a source error lacks the empty state:\n%s", body)
	}
	r.Render("/feed")
	if src.calls != 2 {
		t.Errorf("source calls = %d, want 2 (an error must not be cached)", src.calls)
	}
}

func TestSetPostsFeedReachesFallbackAndSitemap(t *testing.T) {
	site := newSite([]byte(testTemplate), testBaseURL, nil, nil, nil)
	ev := eventItem()
	site.SetPostsFeed(&fakePostsSource{items: []feed.Item{ev}})

	if body := string(site.renderer.Render("/feed")); !strings.Contains(body, `id="`+ev.ID+`"`) {
		t.Errorf("/feed fallback does not list the item after SetPostsFeed:\n%s", body)
	}

	b, err := site.sitemap.Build()
	if err != nil {
		t.Fatal(err)
	}
	var parsed urlset
	if err := xml.Unmarshal(b, &parsed); err != nil {
		t.Fatal(err)
	}
	want := ev.PostedAt.UTC().Format("2006-01-02")
	for _, u := range parsed.URLs {
		if u.Loc == testBaseURL+"/feed" {
			if u.LastMod != want {
				t.Errorf("/feed lastmod = %q, want %q", u.LastMod, want)
			}
			return
		}
	}
	t.Errorf("sitemap lacks /feed:\n%s", b)
}

func TestFeedRouteMeta(t *testing.T) {
	r := feedRenderer(nil)
	body := string(r.Render("/feed"))
	for _, w := range []string{
		"<title>The Feed — Open Circuit SF</title>",
		`rel="canonical" href="` + testBaseURL + `/feed"`,
	} {
		if !strings.Contains(body, w) {
			t.Errorf("/feed lacks %q:\n%s", w, body)
		}
	}
	if got, want := r.static["/feed"].OGImage, r.static["/"].OGImage; got == "" || got != want {
		t.Errorf("/feed og:image = %q, want the default card %q", got, want)
	}
}

// #0780: a note's picture shows in the fallback with its alt text.
func TestFeedIndexFallbackShowsNoteImage(t *testing.T) {
	nt := noteItem()
	nt.Image = &feed.Image{URL: testBaseURL + "/media/n.png", Alt: "A board"}
	body := string(feedRenderer(&fakePostsSource{items: []feed.Item{nt}}).Render("/feed"))
	if want := `<img src="` + testBaseURL + `/media/n.png" alt="A board"`; !strings.Contains(body, want) {
		t.Errorf("fallback lacks %q", want)
	}
}
