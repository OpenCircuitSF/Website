package seo

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/brennanMKE/OpenCircuitSF/internal/feed"
)

type fakePostsSource struct {
	items     []feed.Item
	err       error
	calls     int
	gotBefore *feed.Cursor
	gotLimit  int
	gotKind   feed.Kind
}

func (f *fakePostsSource) List(_ context.Context, before *feed.Cursor, limit int, kind feed.Kind) ([]feed.Item, error) {
	f.calls++
	f.gotBefore, f.gotLimit, f.gotKind = before, limit, kind
	return f.items, f.err
}

func strp(s string) *string { return &s }

func eventItem() feed.Item {
	return feed.Item{
		ID:       "ev-abc123",
		Kind:     feed.KindEvent,
		PostedAt: time.Date(2026, 11, 20, 9, 30, 0, 0, time.FixedZone("PST", -8*3600)),
		Text:     "Solder night is on. Bring a kit.",
		Hashtags: []string{"electronics"},
		Link:     &feed.Link{URL: testBaseURL + "/events/solder-night", Title: "Solder night", ImageURL: testBaseURL + "/img.png"},
		Channels: []feed.Channel{
			{Name: "bluesky", Label: "Bluesky", URL: strp("https://bsky.app/profile/x/post/1")},
			{Name: "mastodon", Label: "Mastodon", URL: strp("https://mastodon.social/@x/2")},
			{Name: "discord", Label: "Discord"},
		},
	}
}

func parsePosts(t *testing.T, b []byte) atomFeed {
	t.Helper()
	var f atomFeed
	if err := xml.Unmarshal(b, &f); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b)
	}
	return f
}

func TestPostsFeed_EntryShape(t *testing.T) {
	it := eventItem()
	src := &fakePostsSource{items: []feed.Item{it}}
	b, err := NewPostsFeed(testBaseURL, src).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if src.gotLimit != 20 || src.gotBefore != nil || src.gotKind != "" {
		t.Errorf("List args = %v %d %q", src.gotBefore, src.gotLimit, src.gotKind)
	}
	f := parsePosts(t, b)
	if len(f.Entries) != 1 {
		t.Fatalf("entries = %d", len(f.Entries))
	}
	e := f.Entries[0]
	if e.ID != testBaseURL+"/feed#"+it.ID {
		t.Errorf("id = %q", e.ID)
	}
	if e.Title != "Solder night" {
		t.Errorf("title = %q", e.Title)
	}
	if len(e.Links) != 3 {
		t.Fatalf("links = %+v", e.Links)
	}
	if e.Links[0] != (atomLink{Href: it.Link.URL, Type: "text/html"}) {
		t.Errorf("main link = %+v", e.Links[0])
	}
	wantRel := []atomLink{
		{Rel: "related", Href: "https://bsky.app/profile/x/post/1", Title: "Bluesky"},
		{Rel: "related", Href: "https://mastodon.social/@x/2", Title: "Mastodon"},
	}
	if !reflect.DeepEqual(e.Links[1:], wantRel) {
		t.Errorf("related = %+v", e.Links[1:])
	}
	if e.Published != "2026-11-20T17:30:00Z" || e.Updated != e.Published {
		t.Errorf("published/updated = %q/%q", e.Published, e.Updated)
	}
	if e.Summary != it.Text {
		t.Errorf("summary = %q", e.Summary)
	}
}

func TestPostsFeed_NoteWithoutLinkUsesPermalink(t *testing.T) {
	long := strings.Repeat("x", 110)
	it := feed.Item{
		ID: "note-1", Kind: feed.KindNote, PostedAt: time.Now(),
		Text:     "\n  " + long + "\nsecond",
		Channels: []feed.Channel{{Name: "discord", Label: "Discord"}, {Name: "bluesky", Label: "Bluesky", URL: strp("https://bsky.app/p/9")}},
	}
	b, err := NewPostsFeed(testBaseURL, &fakePostsSource{items: []feed.Item{it}}).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	e := parsePosts(t, b).Entries[0]
	if e.Links[0] != (atomLink{Href: "https://bsky.app/p/9"}) {
		t.Errorf("main link = %+v", e.Links[0])
	}
	if utf8.RuneCountInString(e.Title) != 80 || !strings.HasSuffix(e.Title, "…") {
		t.Errorf("title = %q (%d runes)", e.Title, utf8.RuneCountInString(e.Title))
	}
	for _, c := range []struct{ in, want string }{
		{"", "Post"},
		{"  \n \n", "Post"},
		{"\n hello \nworld", "hello"},
	} {
		if got := postsEntryTitle(c.in); got != c.want {
			t.Errorf("postsEntryTitle(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPostsFeed_ValidAtomAndStableIDs(t *testing.T) {
	older := eventItem()
	older.ID = "ev-older"
	older.PostedAt = older.PostedAt.Add(-24 * time.Hour)
	src := &fakePostsSource{items: []feed.Item{eventItem(), older}}
	ids := func() ([]string, atomFeed) {
		b, err := NewPostsFeed(testBaseURL, src).Build(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(b, []byte(`<feed xmlns="http://www.w3.org/2005/Atom">`)) {
			t.Errorf("missing Atom namespace root")
		}
		f := parsePosts(t, b)
		var out []string
		for _, e := range f.Entries {
			out = append(out, e.ID)
		}
		return out, f
	}
	a, f := ids()
	b, _ := ids()
	if !reflect.DeepEqual(a, b) || len(a) != 2 {
		t.Errorf("ids differ: %v vs %v", a, b)
	}
	if f.ID != testBaseURL+"/feed.xml" || len(f.Links) != 2 || f.Links[0].Href != testBaseURL+"/feed.xml" || f.Links[0].Rel != "self" {
		t.Errorf("feed id/links = %q %+v", f.ID, f.Links)
	}
	if f.Updated != f.Entries[0].Updated {
		t.Errorf("updated = %q, want newest %q", f.Updated, f.Entries[0].Updated)
	}
}

func TestPostsFeed_NoPrivateFields(t *testing.T) {
	b, err := NewPostsFeed(testBaseURL, &fakePostsSource{items: []feed.Item{eventItem()}}).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	elems := map[string]bool{"feed": true, "title": true, "id": true, "link": true, "author": true, "name": true, "updated": true, "entry": true, "published": true, "summary": true}
	attrs := map[string]bool{"xmlns": true, "rel": true, "href": true, "type": true, "title": true}
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !elems[se.Name.Local] {
			t.Errorf("unexpected element %q", se.Name.Local)
		}
		for _, a := range se.Attr {
			if !attrs[a.Name.Local] {
				t.Errorf("unexpected attribute %q on %q", a.Name.Local, se.Name.Local)
			}
		}
	}
	for _, bad := range []string{"go.opencircuitsf.com", "utm_", "discord", "electronics", "img.png"} {
		if bytes.Contains(b, []byte(bad)) {
			t.Errorf("body contains %q", bad)
		}
	}
}

func TestPostsFeed_NilSourceIsEmptyFeed(t *testing.T) {
	b, err := NewPostsFeed(testBaseURL, nil).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f := parsePosts(t, b)
	if len(f.Entries) != 0 || f.Title != "Open Circuit SF posts" {
		t.Errorf("feed = %+v", f)
	}
	if bytes.Contains(b, []byte("<updated>")) {
		t.Errorf("empty feed has <updated>:\n%s", b)
	}
}

func TestPostsFeed_SiteInvalidateClearsCache(t *testing.T) {
	site := NewSite([]byte(testTemplate), testBaseURL, nil, nil)
	src := &fakePostsSource{items: []feed.Item{eventItem()}}
	site.SetPostsFeed(src)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := site.posts.Render(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if src.calls != 1 {
		t.Fatalf("calls = %d, want 1 (cached)", src.calls)
	}
	site.Invalidate()
	if _, err := site.posts.Render(ctx); err != nil {
		t.Fatal(err)
	}
	if src.calls != 2 {
		t.Errorf("calls = %d after Invalidate, want 2", src.calls)
	}
}

func TestPostsFeedHandler(t *testing.T) {
	site := NewSite([]byte(testTemplate), testBaseURL, nil, nil)
	src := &fakePostsSource{items: []feed.Item{eventItem()}}
	site.SetPostsFeed(src)
	rec := httptest.NewRecorder()
	site.PostsFeedHandler()(rec, httptest.NewRequest(http.MethodGet, "/feed.xml", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/atom+xml; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=60" {
		t.Errorf("Cache-Control = %q", got)
	}

	bad := &fakePostsSource{err: errors.New("boom")}
	site.SetPostsFeed(bad)
	for i := 1; i <= 2; i++ {
		rec = httptest.NewRecorder()
		site.PostsFeedHandler()(rec, httptest.NewRequest(http.MethodGet, "/feed.xml", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("error status = %d", rec.Code)
		}
		if bad.calls != i {
			t.Errorf("calls = %d, want %d (errors are not cached)", bad.calls, i)
		}
	}
}

// TestHeadAdvertisesPostsFeed is #0749: both heads carry exactly one posts
// feed alternate link beside the archive feed's. Tokenized, never regexed.
func TestHeadAdvertisesPostsFeed(t *testing.T) {
	for _, p := range []string{"../../web/index.html", "../../web/dist/index.html"} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		z := html.NewTokenizer(bytes.NewReader(raw))
		posts, archive := 0, 0
		for {
			tt := z.Next()
			if tt == html.ErrorToken {
				if z.Err() != io.EOF {
					t.Fatalf("%s: tokenize: %v", p, z.Err())
				}
				break
			}
			if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
				continue
			}
			tok := z.Token()
			if tok.Data != "link" {
				continue
			}
			a := map[string]string{}
			for _, at := range tok.Attr {
				a[at.Key] = at.Val
			}
			if !strings.EqualFold(a["rel"], "alternate") || a["type"] != "application/atom+xml" {
				continue
			}
			if a["href"] == "/feed.xml" && a["title"] == "Open Circuit SF posts" {
				posts++
			}
			if a["href"] == "/archive/feed.xml" {
				archive++
			}
		}
		if posts != 1 || archive != 1 {
			t.Errorf("%s: posts=%d archive=%d, want 1 each", p, posts, archive)
		}
	}
}

// TestPostsFeedLinksToFeedPage: the Atom feed links back to the /feed page (#0747).
func TestPostsFeedLinksToFeedPage(t *testing.T) {
	b, err := NewPostsFeed(testBaseURL, &fakePostsSource{items: []feed.Item{eventItem()}}).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := atomLink{Rel: "alternate", Href: testBaseURL + "/feed", Type: "text/html"}
	for _, l := range parsePosts(t, b).Links {
		if l == want {
			return
		}
	}
	t.Errorf("feed links lack %+v:\n%s", want, b)
}

// #0780: a note's own image is one enclosure link; an event has none.
func TestPostsFeed_NoteImageEnclosure(t *testing.T) {
	nt := feed.Item{
		ID: "note-img", Kind: feed.KindNote, PostedAt: time.Now(), Text: "pic",
		Image:    &feed.Image{URL: testBaseURL + "/media/n.png", Alt: "A board"},
		Channels: []feed.Channel{{Name: "bluesky", Label: "Bluesky", URL: strp("https://bsky.app/p/9")}},
	}
	b, err := NewPostsFeed(testBaseURL, &fakePostsSource{items: []feed.Item{nt, eventItem()}}).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f := parsePosts(t, b)
	count := func(e atomEntry) (n int, got atomLink) {
		for _, l := range e.Links {
			if l.Rel == "enclosure" {
				n++
				got = l
			}
		}
		return
	}
	n, l := count(f.Entries[0])
	if want := (atomLink{Rel: "enclosure", Href: testBaseURL + "/media/n.png", Type: "image/png", Title: "A board"}); n != 1 || l != want {
		t.Errorf("note enclosures = %d, %+v", n, l)
	}
	if n, _ := count(f.Entries[1]); n != 0 {
		t.Errorf("event has %d enclosures", n)
	}
	if imageMIME("/media/a.JPG") != "image/jpeg" {
		t.Error("jpg mime")
	}
}
