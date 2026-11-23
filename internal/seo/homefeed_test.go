package seo

import (
	"encoding/xml"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/feed"
)

// #0748: the home page's "Latest from the feed" strip in the server
// fallback, its copy guard against Home.svelte, and "/"'s sitemap lastmod.

func homeNote(id, text string, at time.Time) feed.Item {
	return feed.Item{
		ID:       id,
		Kind:     feed.KindNote,
		PostedAt: at,
		Text:     text,
		Channels: []feed.Channel{
			{Name: "bluesky", Label: "Bluesky", URL: strp("https://bsky.app/profile/example.test/post/" + id)},
		},
	}
}

func homeFeedRenderer(ws WorkshopSource, src PostsSource) *Renderer {
	r := newTestRenderer(ws)
	if src != nil {
		r.setPostsSource(src)
	}
	return r
}

func notes(n int) []feed.Item {
	base := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	var out []feed.Item
	for i := 0; i < n; i++ {
		id := "n" + string(rune('a'+i))
		out = append(out, homeNote(id, "Note text "+id, base.Add(-time.Duration(i)*time.Hour)))
	}
	return out
}

func TestHomeFeedStripRendersLatestPosts(t *testing.T) {
	src := &fakePostsSource{items: notes(4)}
	body := string(homeFeedRenderer(nil, src).Render("/"))
	for _, w := range []string{
		"<h2>" + homeFeedH2 + "</h2>",
		"Note text na", "Note text nb", "Note text nc",
		`<a href="/feed">all posts →</a>`,
		"https://bsky.app/profile/example.test/post/na",
	} {
		if !strings.Contains(body, w) {
			t.Errorf("home fallback lacks %q:\n%s", w, body)
		}
	}
	if strings.Contains(body, "Note text nd") {
		t.Errorf("home fallback shows a fourth post:\n%s", body)
	}
	if src.gotLimit != homeFeedFetch || src.gotKind != "" || src.gotBefore != nil {
		t.Errorf("List(before=%v, limit=%d, kind=%q), want (nil, %d, \"\")", src.gotBefore, src.gotLimit, src.gotKind, homeFeedFetch)
	}
	if i, j := strings.Index(body, homeNextUpH2), strings.Index(body, homeFeedH2); i < 0 || j < i {
		t.Errorf("the strip (%d) does not come after Next up (%d)", j, i)
	}
}

func TestHomeFeedStripSkipsNextUpEvents(t *testing.T) {
	ws := fakeWorkshopSource{"solder-night": {Slug: "solder-night", Title: "Solder night", Status: WorkshopPublished, Published: true, StartsAt: "2099-01-02T18:00:00Z"}}
	ev := eventItem()
	note := homeNote("n1", "A plain note", ev.PostedAt.Add(-time.Hour))
	body := string(homeFeedRenderer(ws, &fakePostsSource{items: []feed.Item{ev, note}}).Render("/"))
	if !strings.Contains(body, "A plain note") {
		t.Errorf("home strip lacks the note:\n%s", body)
	}
	if strings.Contains(body, ev.Text) {
		t.Errorf("home strip shows a post about an event already in Next up:\n%s", body)
	}
}

func TestHomeFeedStripOmittedWhenEmpty(t *testing.T) {
	ws := fakeWorkshopSource{"solder-night": {Slug: "solder-night", Title: "Solder night", Status: WorkshopPublished, Published: true, StartsAt: "2099-01-02T18:00:00Z"}}
	for name, src := range map[string]PostsSource{
		"no source":       nil,
		"only next-up ev": &fakePostsSource{items: []feed.Item{eventItem()}},
	} {
		body := string(homeFeedRenderer(ws, src).Render("/"))
		if strings.Contains(body, homeFeedH2) || strings.Contains(body, homeFeedAll+" →") {
			t.Errorf("%s: home fallback renders an empty strip:\n%s", name, body)
		}
	}
}

func TestHomeFeedStripSourceErrorIsNotCached(t *testing.T) {
	src := &fakePostsSource{err: errors.New("boom")}
	r := homeFeedRenderer(nil, src)
	body := string(r.Render("/"))
	if strings.Contains(body, homeFeedH2) {
		t.Errorf("home fallback renders the strip on a source error:\n%s", body)
	}
	if !strings.Contains(body, "<h2>"+homeNextUpH2+"</h2>") {
		t.Errorf("home fallback lost Next up on a posts error:\n%s", body)
	}
	r.Render("/")
	if src.calls != 2 {
		t.Errorf("source calls = %d, want 2 (an error must not be cached)", src.calls)
	}
}

func TestFeedEventSlug(t *testing.T) {
	link := func(u string) *feed.Link { return &feed.Link{URL: u} }
	for _, c := range []struct {
		name string
		it   feed.Item
		want string
	}{
		{"event", feed.Item{Kind: feed.KindEvent, Link: link(testBaseURL + "/events/hack-night-dec")}, "hack-night-dec"},
		{"trailing slash", feed.Item{Kind: feed.KindEvent, Link: link(testBaseURL + "/events/hack-night-dec/")}, "hack-night-dec"},
		{"escaped", feed.Item{Kind: feed.KindEvent, Link: link("http://localhost:8080/events/a%20b")}, "a b"},
		{"nested", feed.Item{Kind: feed.KindEvent, Link: link(testBaseURL + "/events/x/y")}, ""},
		{"nil link", feed.Item{Kind: feed.KindEvent}, ""},
		{"guide", feed.Item{Kind: feed.KindGuide, Link: link(testBaseURL + "/guides/x")}, ""},
		{"note linking an event", feed.Item{Kind: feed.KindNote, Link: link(testBaseURL + "/events/x")}, ""},
		{"unparsable", feed.Item{Kind: feed.KindEvent, Link: link("://")}, ""},
	} {
		if got := feedEventSlug(c.it); got != c.want {
			t.Errorf("%s: feedEventSlug = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestHomeFeedCopyMatchesSvelteView(t *testing.T) {
	home, err := os.ReadFile(repoPath("web/src/views/Home.svelte"))
	if err != nil {
		t.Fatalf("reading Home.svelte: %v", err)
	}
	src := normalizeSourceForCopyGuard(string(home), extractAppName(t))
	if !regexp.MustCompile(`<h2[^>]*>\s*` + regexp.QuoteMeta(homeFeedH2) + `\s*<`).MatchString(src) {
		t.Errorf("Home.svelte has no <h2> reading %q -- the home strip's server fallback has drifted from the SPA view", homeFeedH2)
	}
	if !regexp.MustCompile(`<a[^>]*href="/feed"[^>]*>\s*` + regexp.QuoteMeta(homeFeedAll) + `\s*<`).MatchString(src) {
		t.Errorf("Home.svelte has no <a href=\"/feed\"> reading %q -- the home strip's server fallback has drifted from the SPA view", homeFeedAll)
	}
}

func TestSitemapHomeLastmodIncludesNewestPost(t *testing.T) {
	ws := fakeWorkshopSource{"w": {Slug: "w", Title: "W", Status: WorkshopPublished, Published: true, StartsAt: "2099-01-02T18:00:00Z", UpdatedAt: "2026-11-01"}}
	for _, c := range []struct {
		posted time.Time
		want   string
	}{
		{time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC), "2026-11-20"},
		{time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC), "2026-11-01"},
	} {
		site := newSite([]byte(testTemplate), testBaseURL, ws, nil, nil)
		site.SetPostsFeed(&fakePostsSource{items: []feed.Item{homeNote("n1", "x", c.posted)}})
		b, err := site.sitemap.Build()
		if err != nil {
			t.Fatal(err)
		}
		var parsed urlset
		if err := xml.Unmarshal(b, &parsed); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, u := range parsed.URLs {
			if u.Loc == testBaseURL+"/" {
				found = true
				if u.LastMod != c.want {
					t.Errorf("/ lastmod = %q, want %q", u.LastMod, c.want)
				}
			}
		}
		if !found {
			t.Errorf("sitemap lacks /:\n%s", b)
		}
	}
}
