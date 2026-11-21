package guideposts

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
	"github.com/brennanMKE/OpenCircuitSF/internal/shortlinks"
)

// ShortLinker is the part of the ShortLinks client the Linker uses.
// *outreachconn.LiveShortLinks satisfies it.
type ShortLinker interface {
	Enabled() bool
	Me(ctx context.Context) (*shortlinks.Me, error)
	EnsureCampaign(ctx context.Context, slug string, req shortlinks.CreateCampaignRequest) (*shortlinks.Campaign, error)
	CreateLink(ctx context.Context, req shortlinks.CreateLinkRequest) (*shortlinks.Link, error)
}

// Linker mints a draft's tracked short link.
type Linker struct {
	store *Store
	sl    ShortLinker
}

// NewLinker builds a Linker.
func NewLinker(store *Store, sl ShortLinker) *Linker {
	return &Linker{store: store, sl: sl}
}

// Ensure gives post id its short link (an untracked standalone post needs
// none, and is returned as is), in the post's own campaign, unless it
// already has one. It never runs inside a transaction. ShortLinks
// de-duplicates on the post's unique destination, so a retry after a lost
// write gets the same link back. On failure the draft is kept unlinked and
// the error returned (wrapping shortlinks.ErrUnavailable when ShortLinks is
// not configured). minted is true only when this call stored the link.
func (l *Linker) Ensure(ctx context.Context, id int64) (post Post, minted bool, err error) {
	p, err := l.store.Get(ctx, id)
	if err != nil {
		return Post{}, false, err
	}
	if p.ShortURL != nil || !p.Tracked {
		return p, false, nil
	}
	if l.sl == nil || !l.sl.Enabled() {
		return p, false, fmt.Errorf("guideposts: ShortLinks is not configured: %w", shortlinks.ErrUnavailable)
	}
	ch, _ := outreach.ChannelByName(p.Channel)
	sid := strconv.FormatInt(p.ID, 10)
	desc, utmCampaign := "Topic guide social posts", "guides"
	var title string
	if p.Kind == KindStandalone {
		desc, utmCampaign = "Standalone social posts", "posts"
		title = "Standalone " + ch.Label + " post " + sid
	} else {
		g, ok := topic(p.GuideSlug)
		if !ok {
			return p, false, ErrUnknownGuide
		}
		title = g.Title + " — " + ch.Label + " guide post " + sid
	}
	if p.DestinationURL == nil {
		return p, false, errors.New("guideposts: tracked post has no destination")
	}
	dest := *p.DestinationURL
	me, err := l.sl.Me(ctx)
	if err != nil {
		return p, false, err
	}
	base := strings.TrimRight(me.BaseURL, "/")
	if base == "" {
		return p, false, errors.New("guideposts: ShortLinks reported no short-link host")
	}
	camp, err := l.sl.EnsureCampaign(ctx, p.CampaignSlug, shortlinks.CreateCampaignRequest{
		Description: desc, DefaultUTMCampaign: utmCampaign,
	})
	if err != nil {
		return p, false, err
	}
	link, err := l.sl.CreateLink(ctx, shortlinks.CreateLinkRequest{
		DestinationURL: dest,
		Title:          title,
		CampaignSlug:   camp.Slug,
		UTMSource:      ch.UTMSource, UTMMedium: "social", UTMCampaign: utmCampaign, UTMContent: Ref(p),
		Placement: ch.Name,
	})
	if err != nil {
		return p, false, err
	}
	if link.DestinationURL != dest {
		return p, false, ErrForeignLink
	}
	return l.store.SetLink(ctx, p.ID, link.Key, shortlinks.ShortURL(base, link.Key), camp.Slug)
}
