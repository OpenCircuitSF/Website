package feed

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/OpenCircuitSF/internal/guides"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
	"github.com/brennanMKE/OpenCircuitSF/internal/workshops"
)

// Store reads the posts feed. A nil *Store lists nothing, so STORAGE=json
// wiring can pass one.
type Store struct {
	pool    *pgxpool.Pool
	baseURL string
}

// NewStore returns a Store; baseURL is the site's BASE_URL.
func NewStore(pool *pgxpool.Pool, baseURL string) *Store {
	return &Store{pool: pool, baseURL: strings.TrimRight(baseURL, "/")}
}

// sentRow is one channel's sent copy.
type sentRow struct {
	channel   string
	body      string
	shortURL  string
	postedAt  time.Time
	remoteURL string
	hidden    bool
	ref       RowRef // the database row (#0750)
}

// group is the rows of one post. key is internal and never leaves the
// package.
type group struct {
	key  string
	kind Kind
	rows []sentRow

	// guide / note
	guideSlug string
	linkURL   string
	// note: its image (#0780), from the first row that has one
	imagePath, imageAlt string

	// event
	wave     string
	workshop workshops.Workshop

	id string
}

func (g *group) earliest() time.Time {
	var t time.Time
	for i, r := range g.rows {
		if i == 0 || r.postedAt.Before(t) {
			t = r.postedAt
		}
	}
	return t
}

// List returns up to limit items, newest first, strictly after before when
// it is given. kind "" means every kind. limit <= 0 is 10; above 50 is 50.
func (s *Store) List(ctx context.Context, before *Cursor, limit int, kind Kind) ([]Item, error) {
	switch kind {
	case "", KindEvent, KindGuide, KindNote:
	default:
		return nil, ErrBadKind
	}
	if s == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	groups, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	assignIDs(groups)
	items := []Item{}
	for _, g := range groups {
		if kind != "" && g.kind != kind {
			continue
		}
		it, ok := s.item(g)
		if !ok {
			continue
		}
		if before != nil && !afterCursor(it, *before) {
			continue
		}
		items = append(items, it)
	}
	sort.Slice(items, func(i, j int) bool {
		return ahead(items[i].PostedAt, items[i].ID, items[j].PostedAt, items[j].ID)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

// afterCursor reports whether it comes strictly after c in the feed order.
func afterCursor(it Item, c Cursor) bool {
	return ahead(c.PostedAt, c.ID, it.PostedAt, it.ID)
}

func (s *Store) load(ctx context.Context) ([]*group, error) {
	byKey := map[string]*group{}
	var order []*group
	get := func(key string, mk func() *group) *group {
		if g, ok := byKey[key]; ok {
			return g
		}
		g := mk()
		g.key = key
		byKey[key] = g
		order = append(order, g)
		return g
	}

	rows, err := s.pool.Query(ctx, `
		SELECT p.id, p.kind, p.guide_slug, p.post_group, p.channel, p.body, p.link_url, p.short_url,
		       p.posted_at, p.remote_url, p.feed_hidden,
		       p.image_path, p.image_alt
		  FROM guide_posts p
		 WHERE p.status = 'posted' AND p.remote_id IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("feed: guide posts: %w", err)
	}
	for rows.Next() {
		var kind, slug, pg string
		var link, short, remote, imgPath, imgAlt *string
		var id int64
		var r sentRow
		if err := rows.Scan(&id, &kind, &slug, &pg, &r.channel, &r.body, &link, &short, &r.postedAt, &remote, &r.hidden, &imgPath, &imgAlt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("feed: guide posts: %w", err)
		}
		r.shortURL, r.remoteURL = deref(short), deref(remote)
		r.ref = RowRef{Source: SourceGuidePost, ID: id}
		k := KindGuide
		if kind == "standalone" {
			k = KindNote
		}
		g := get("g:"+pg, func() *group { return &group{kind: k, guideSlug: slug} })
		if g.linkURL == "" {
			g.linkURL = deref(link)
		}
		if g.imagePath == "" && imgPath != nil {
			g.imagePath, g.imageAlt = *imgPath, deref(imgAlt)
		}
		g.rows = append(g.rows, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("feed: guide posts: %w", err)
	}

	rows, err = s.pool.Query(ctx, `
		SELECT o.id, p.id, p.wave, p.channel, p.body, p.short_url, p.posted_at, p.remote_url, p.feed_hidden,
		       w.slug, w.title, w.status, w.published_at, w.cover_image, w.cover_alt
		  FROM outreach_posts p
		  JOIN outreach o ON o.id = p.outreach_id
		  JOIN workshops w ON w.id = o.workshop_id
		 WHERE p.status = 'posted' AND p.remote_id IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("feed: outreach posts: %w", err)
	}
	for rows.Next() {
		var oid, pid int64
		var wave string
		var short, remote *string
		var r sentRow
		var w workshops.Workshop
		if err := rows.Scan(&oid, &pid, &wave, &r.channel, &r.body, &short, &r.postedAt, &remote, &r.hidden,
			&w.Slug, &w.Title, &w.Status, &w.PublishedAt, &w.CoverImage, &w.CoverAlt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("feed: outreach posts: %w", err)
		}
		r.shortURL, r.remoteURL = deref(short), deref(remote)
		r.ref = RowRef{Source: SourceOutreachPost, ID: pid}
		g := get(fmt.Sprintf("e:%d:%s", oid, wave), func() *group { return &group{kind: KindEvent, wave: wave, workshop: w} })
		g.rows = append(g.rows, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("feed: outreach posts: %w", err)
	}

	// Keep only automatic channels, and one row per channel (the earliest).
	for _, g := range order {
		kept := g.rows[:0]
		idx := map[string]int{}
		for _, r := range g.rows {
			ch, ok := outreach.ChannelByName(r.channel)
			if !ok || !ch.Automatic {
				continue
			}
			if i, ok := idx[r.channel]; ok {
				if r.postedAt.Before(kept[i].postedAt) {
					kept[i] = r
				}
				continue
			}
			idx[r.channel] = len(kept)
			kept = append(kept, r)
		}
		g.rows = kept
	}
	out := order[:0]
	for _, g := range order {
		if len(g.rows) > 0 {
			out = append(out, g)
		}
	}
	return out, nil
}

// baseID is a group's public id before collisions are resolved.
func (g *group) baseID() string {
	t := g.earliest().In(pacific)
	switch g.kind {
	case KindEvent:
		return g.workshop.Slug + "-" + g.wave
	case KindGuide:
		return g.guideSlug + "-" + t.Format("2006-01-02")
	default:
		return "note-" + t.Format("2006-01-02-1504")
	}
}

// assignIDs gives every group its public id. Groups are taken oldest first
// (then by internal key); the first keeps the base id, later ones get -2,
// -3, …. It runs over every sent group, hidden or not, so hiding one item
// never renames another.
func assignIDs(groups []*group) {
	sorted := append([]*group(nil), groups...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i].earliest(), sorted[j].earliest()
		if !a.Equal(b) {
			return a.Before(b)
		}
		return sorted[i].key < sorted[j].key
	})
	used := map[string]bool{}
	for _, g := range sorted {
		base := g.baseID()
		id := base
		for n := 2; used[id]; n++ {
			id = base + "-" + strconv.Itoa(n)
		}
		used[id] = true
		g.id = id
	}
}

// item builds g's public item, or false when it should not be shown.
func (s *Store) item(g *group) (Item, bool) {
	var visible []sentRow
	for _, r := range g.rows {
		if !r.hidden {
			visible = append(visible, r)
		}
	}
	if len(visible) == 0 {
		return Item{}, false
	}
	var link *Link
	var image *Image
	switch g.kind {
	case KindEvent:
		if !g.workshop.IsPublic() {
			return Item{}, false
		}
		link = &Link{URL: s.baseURL + "/events/" + g.workshop.Slug, Title: g.workshop.Title}
		cover, alt := strings.TrimSpace(deref(g.workshop.CoverImage)), strings.TrimSpace(deref(g.workshop.CoverAlt))
		if cover != "" && alt != "" {
			switch {
			case strings.HasPrefix(cover, "/"):
				link.ImageURL, link.ImageAlt = s.baseURL+cover, alt
			case strings.HasPrefix(cover, "http://"), strings.HasPrefix(cover, "https://"):
				link.ImageURL, link.ImageAlt = cover, alt
			}
		}
	case KindGuide:
		gd, ok := guides.Lookup(g.guideSlug)
		if !ok || gd.Kind != guides.Topic {
			return Item{}, false
		}
		link = &Link{
			URL:      s.baseURL + gd.Path(),
			Title:    gd.Title,
			ImageURL: s.baseURL + "/guides/" + gd.Slug + "/thumb.jpg",
			ImageAlt: gd.Title,
		}
	case KindNote:
		if g.linkURL != "" {
			title := g.linkURL
			if u, err := url.Parse(g.linkURL); err == nil && u.Host != "" {
				title = strings.TrimPrefix(u.Host, "www.")
			}
			link = &Link{URL: g.linkURL, Title: title}
		}
		if g.imagePath != "" && g.imageAlt != "" {
			image = &Image{URL: s.baseURL + g.imagePath, Alt: g.imageAlt}
		}
	}

	var channels []Channel
	anyURL := false
	for _, ch := range outreach.Channels() {
		for _, r := range visible {
			if r.channel != ch.Name {
				continue
			}
			c := Channel{Name: ch.Name, Label: ch.Label}
			if ch.PublicPermalink && r.remoteURL != "" {
				u := r.remoteURL
				c.URL = &u
				anyURL = true
			}
			channels = append(channels, c)
		}
	}
	if !anyURL {
		return Item{}, false
	}

	var trs []textRow
	for _, r := range visible {
		trs = append(trs, textRow{channel: r.channel, body: r.body, shortURL: r.shortURL})
	}
	tr, _ := pickText(trs)
	direct := ""
	if link != nil {
		direct = link.URL
	}
	text := cleanText(tr.body, tr.shortURL, direct)

	posted := visible[0].postedAt
	for _, r := range visible[1:] {
		if r.postedAt.Before(posted) {
			posted = r.postedAt
		}
	}
	return Item{
		ID:       g.id,
		Kind:     g.kind,
		PostedAt: posted.In(pacific),
		Text:     text,
		Hashtags: hashtags(text),
		Link:     link,
		Image:    image,
		Channels: channels,
	}, true
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
