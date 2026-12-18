package seo

import (
	"context"
	"encoding/xml"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/brennanMKE/OpenCircuitSF/internal/feed"
)

// #0749: an Atom feed of every sent social post at GET /feed.xml, built from
// internal/feed (#0744) and reusing feed.go's Atom structs. Separate from the
// newsletter's /archive/feed.xml. Entries carry only the post's text, time,
// direct link and public permalinks -- no short links, no UTM tags, no
// hashtags, kind or channel names without a URL; a note's own image is an
// enclosure link (#0780).

// postsFeedMaxEntries caps the posts feed's entry count, like feedMaxEntries.
const postsFeedMaxEntries = 20

// postsTitleMaxRunes caps an entry title derived from the post's text.
const postsTitleMaxRunes = 80

// PostsSource is the narrow read seam over the posts feed; *feed.Store
// satisfies it. Nil under STORAGE=json, which yields an empty feed.
type PostsSource interface {
	List(ctx context.Context, before *feed.Cursor, limit int, kind feed.Kind) ([]feed.Item, error)
}

// PostsFeed generates and caches the posts Atom feed. Safe for concurrent
// use; the same TTL-cache shape as Feed, cleared by Site.Invalidate.
type PostsFeed struct {
	baseURL string

	ttl time.Duration
	now func() time.Time

	mu      sync.RWMutex
	src     PostsSource
	cached  []byte
	expires time.Time
}

// NewPostsFeed constructs a PostsFeed over baseURL (no trailing slash) and an
// optional source.
func NewPostsFeed(baseURL string, src PostsSource) *PostsFeed {
	return &PostsFeed{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		src:     src,
		ttl:     defaultCacheTTL,
		now:     time.Now,
	}
}

// setSource swaps the source and clears the cache.
func (p *PostsFeed) setSource(src PostsSource) {
	p.mu.Lock()
	p.src = src
	p.cached = nil
	p.mu.Unlock()
}

// Build generates the feed XML. A source error aborts the build.
func (p *PostsFeed) Build(ctx context.Context) ([]byte, error) {
	out := atomFeed{
		Xmlns: "http://www.w3.org/2005/Atom",
		Title: "Open Circuit SF posts",
		ID:    p.baseURL + "/feed.xml",
		Links: []atomLink{
			{Rel: "self", Href: p.baseURL + "/feed.xml", Type: "application/atom+xml"},
			{Rel: "alternate", Href: p.baseURL + "/feed", Type: "text/html"},
		},
		Author:  atomAuthor{Name: "Open Circuit SF"},
		Entries: []atomEntry{},
	}

	p.mu.RLock()
	src := p.src
	p.mu.RUnlock()

	if src != nil {
		items, err := src.List(ctx, nil, postsFeedMaxEntries, "")
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if len(out.Entries) >= postsFeedMaxEntries {
				break
			}
			out.Entries = append(out.Entries, p.entry(it))
		}
	}
	if len(out.Entries) > 0 {
		out.Updated = out.Entries[0].Updated
	}

	body, err := xml.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}

// entry maps one feed.Item to an Atom entry.
func (p *PostsFeed) entry(it feed.Item) atomEntry {
	var links []atomLink
	if it.Link != nil && it.Link.URL != "" {
		links = append(links, atomLink{Href: it.Link.URL, Type: "text/html"})
	} else {
		for _, c := range it.Channels {
			if c.URL != nil {
				links = append(links, atomLink{Href: *c.URL})
				break
			}
		}
	}
	for _, c := range it.Channels {
		if c.URL == nil {
			continue
		}
		links = append(links, atomLink{Rel: "related", Href: *c.URL, Title: c.Label})
	}
	if it.Image != nil {
		links = append(links, atomLink{Rel: "enclosure", Href: it.Image.URL, Type: imageMIME(it.Image.URL), Title: it.Image.Alt})
	}

	title := ""
	if it.Kind != feed.KindNote && it.Link != nil {
		title = it.Link.Title
	}
	if strings.TrimSpace(title) == "" {
		title = postsEntryTitle(it.Text)
	}

	stamp := it.PostedAt.UTC().Format(time.RFC3339)
	return atomEntry{
		Title:     title,
		ID:        p.baseURL + "/feed#" + it.ID,
		Links:     links,
		Published: stamp,
		Updated:   stamp,
		Summary:   it.Text,
	}
}

// postsEntryTitle is the post text's first non-empty line, trimmed and cut
// to postsTitleMaxRunes with a trailing ellipsis; "Post" when there is none.
func postsEntryTitle(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > postsTitleMaxRunes {
			r := []rune(line)
			return strings.TrimSpace(string(r[:postsTitleMaxRunes-1])) + "…"
		}
		return line
	}
	return "Post"
}

// Render returns the cached feed, rebuilding when the TTL has expired. An
// error is not cached.
func (p *PostsFeed) Render(ctx context.Context) ([]byte, error) {
	p.mu.RLock()
	cached, expires := p.cached, p.expires
	p.mu.RUnlock()
	if cached != nil && p.now().Before(expires) {
		return cached, nil
	}
	body, err := p.Build(ctx)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.cached = body
	p.expires = p.now().Add(p.ttl)
	p.mu.Unlock()
	return body, nil
}

// invalidate clears the cache. Deliberately unexported, like
// Feed.invalidate: an exported Invalidate() would satisfy the
// single-method invalidator seams (invalidator_satisfier_guard_test.go).
func (p *PostsFeed) invalidate() {
	p.mu.Lock()
	p.cached = nil
	p.mu.Unlock()
}

// SetPostsFeed gives the posts feed its source. The same source also feeds
// the /feed fallback HTML and the sitemap's "/feed" lastmod (#0747).
// cmd/opencircuit's servePostgres calls it; under STORAGE=json it is never
// called and all three stay empty.
func (s *Site) SetPostsFeed(src PostsSource) {
	s.posts.setSource(src)
	s.renderer.setPostsSource(src)
	s.sitemap.setPostsSource(src)
}

// PostsFeedHandler serves GET /feed.xml (#0749).
func (s *Site) PostsFeedHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := s.posts.Render(r.Context())
		if err != nil {
			http.Error(w, "failed to build feed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=60")
		_, _ = w.Write(body)
	}
}

// imageMIME is a note image's type for its enclosure link (#0780).
func imageMIME(u string) string {
	if strings.HasSuffix(strings.ToLower(u), ".png") {
		return "image/png"
	}
	return "image/jpeg"
}
