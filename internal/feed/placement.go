package feed

// Placements (#0750) say which database rows are on the posts feed, and
// where. They come from the same load, assignIDs and item steps List uses,
// so the admin pages, v1 and the ocsf tools never re-derive the feed's rules.

import "context"

// Source names the table a feed row comes from.
type Source string

const (
	SourceGuidePost    Source = "guide_posts"
	SourceOutreachPost Source = "outreach_posts"
)

// RowRef is one database row behind the feed.
type RowRef struct {
	Source Source
	ID     int64
}

// Placement is where a row shows on the posts feed.
type Placement struct {
	ItemID string // the item's public id
	URL    string // ItemURL(ItemID)
}

// Placements holds the rows that are on the feed; a row not in it is not.
// A nil map is safe to look up and reports nothing on the feed.
type Placements map[RowRef]Placement

// Guide reports a guide_posts row (guide or standalone).
func (p Placements) Guide(id int64) (Placement, bool) {
	pl, ok := p[RowRef{Source: SourceGuidePost, ID: id}]
	return pl, ok
}

// Outreach reports an outreach_posts row.
func (p Placements) Outreach(id int64) (Placement, bool) {
	pl, ok := p[RowRef{Source: SourceOutreachPost, ID: id}]
	return pl, ok
}

// ItemURL is an item's address on the site: BASE_URL/feed#<id>.
func (s *Store) ItemURL(id string) string { return s.baseURL + "/feed#" + id }

// Placements reports every row on the feed, by the same rules List uses.
// A nil *Store reports none.
func (s *Store) Placements(ctx context.Context) (Placements, error) {
	out := Placements{}
	if s == nil {
		return out, nil
	}
	groups, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	assignIDs(groups)
	for _, g := range groups {
		if _, ok := s.item(g); !ok {
			continue
		}
		for _, r := range g.rows {
			if r.hidden {
				continue
			}
			out[r.ref] = Placement{ItemID: g.id, URL: s.ItemURL(g.id)}
		}
	}
	return out, nil
}
