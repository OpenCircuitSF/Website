package feed

import (
	"context"
	"testing"
	"time"
)

func placements(t *testing.T, s *Store) Placements {
	t.Helper()
	pl, err := s.Placements(context.Background())
	if err != nil {
		t.Fatalf("Placements: %v", err)
	}
	return pl
}

func outreachPostID(t *testing.T, e seededEvent, channel, wave string) int64 {
	t.Helper()
	var id int64
	if err := testDBPool.QueryRow(context.Background(),
		`SELECT id FROM outreach_posts WHERE outreach_id = $1 AND channel = $2 AND wave = $3`,
		e.outreachID, channel, wave).Scan(&id); err != nil {
		t.Fatalf("outreach post id: %v", err)
	}
	return id
}

func wantPlacement(t *testing.T, got Placement, ok bool, itemID string) {
	t.Helper()
	if !ok {
		t.Fatalf("no placement, want %s", itemID)
	}
	if got.ItemID != itemID || got.URL != testBase+"/feed#"+itemID {
		t.Fatalf("placement %+v, want %s", got, itemID)
	}
}

func TestPlacementsMatchList(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	g := topic(t, 0)
	grp := newGroup()
	gb := seedGuidePost(t, gp{slug: g.Slug, group: grp, channel: "bluesky", body: "b", short: "https://go.test/u/p1", postedAt: at, remoteURL: "https://bsky.app/p1"})
	gm := seedGuidePost(t, gp{slug: g.Slug, group: grp, channel: "mastodon", body: "m", short: "https://go.test/u/p2", postedAt: at, remoteURL: "https://masto/p1"})
	note := seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "n", linkURL: "https://example.test/x", postedAt: at.Add(time.Minute), remoteURL: "https://bsky.app/p2"})
	e := seedEvent(t, true, "", "")
	seedOutreachPost(t, e, "bluesky", "announce", "a", "", at, "https://bsky.app/p3")
	seedOutreachPost(t, e, "mastodon", "announce", "a", "", at, "https://masto/p3")

	items := listAll(t, s, "")
	pl := placements(t, s)
	guideID := g.Slug + "-" + at.Format("2006-01-02")
	noteID := "note-" + at.Add(time.Minute).Format("2006-01-02-1504")
	eventID := e.slug + "-announce"
	for _, id := range []string{guideID, noteID, eventID} {
		if _, ok := items[id]; !ok {
			t.Fatalf("List missing %s", id)
		}
	}
	p, ok := pl.Guide(gb)
	wantPlacement(t, p, ok, guideID)
	p, ok = pl.Guide(gm)
	wantPlacement(t, p, ok, guideID)
	p, ok = pl.Guide(note)
	wantPlacement(t, p, ok, noteID)
	p, ok = pl.Outreach(outreachPostID(t, e, "bluesky", "announce"))
	wantPlacement(t, p, ok, eventID)
	p, ok = pl.Outreach(outreachPostID(t, e, "mastodon", "announce"))
	wantPlacement(t, p, ok, eventID)
}

func TestPlacementsOmitOffFeedRows(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	grp := newGroup()
	visible := seedGuidePost(t, gp{kind: "standalone", group: grp, channel: "bluesky", body: "v", postedAt: at, remoteURL: "https://bsky.app/o1"})
	hidden := seedGuidePost(t, gp{kind: "standalone", group: grp, channel: "mastodon", body: "v", postedAt: at, remoteURL: "https://masto/o1", hidden: true})
	allHidden := seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "h", postedAt: at.Add(time.Minute), remoteURL: "https://bsky.app/o2", hidden: true})
	sched := seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "s", status: "scheduled", postedAt: at.Add(2 * time.Minute), remoteID: "-"})
	discordOnly := seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "discord", body: "d", postedAt: at.Add(3 * time.Minute), remoteURL: "https://discord.com/channels/1/2/3"})
	mixed := newGroup()
	discordBeside := seedGuidePost(t, gp{kind: "standalone", group: mixed, channel: "discord", body: "x", postedAt: at.Add(4 * time.Minute), remoteURL: "https://discord.com/channels/1/2/4"})
	seedGuidePost(t, gp{kind: "standalone", group: mixed, channel: "bluesky", body: "x", postedAt: at.Add(4 * time.Minute), remoteURL: "https://bsky.app/o3"})
	draftEvent := seedEvent(t, false, "", "")
	seedOutreachPost(t, draftEvent, "bluesky", "announce", "a", "", at, "https://bsky.app/o4")

	pl := placements(t, s)
	if _, ok := pl.Guide(visible); !ok {
		t.Error("visible sibling missing")
	}
	for name, id := range map[string]int64{"hidden": hidden, "all hidden": allHidden, "scheduled": sched, "discord only": discordOnly} {
		if _, ok := pl.Guide(id); ok {
			t.Errorf("%s row placed", name)
		}
	}
	if _, ok := pl.Guide(discordBeside); !ok {
		t.Error("discord row beside bluesky missing")
	}
	if _, ok := pl.Outreach(outreachPostID(t, draftEvent, "bluesky", "announce")); ok {
		t.Error("unpublished event's row placed")
	}
}

func TestPlacementsIDsMatchCollisionSuffix(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	g := topic(t, 0)
	a := seedGuidePost(t, gp{slug: g.Slug, group: newGroup(), channel: "bluesky", body: "a", short: "https://go.test/u/c1", postedAt: at, remoteURL: "https://bsky.app/c1"})
	b := seedGuidePost(t, gp{slug: g.Slug, group: newGroup(), channel: "bluesky", body: "b", short: "https://go.test/u/c2", postedAt: at.Add(time.Hour), remoteURL: "https://bsky.app/c2"})
	base := g.Slug + "-" + at.Format("2006-01-02")
	items := listAll(t, s, KindGuide)
	if _, ok := items[base+"-2"]; !ok {
		t.Fatalf("List missing %s-2: %v", base, keys(items))
	}
	pl := placements(t, s)
	p, ok := pl.Guide(a)
	wantPlacement(t, p, ok, base)
	p, ok = pl.Guide(b)
	wantPlacement(t, p, ok, base+"-2")
}

func TestPlacementsNilStore(t *testing.T) {
	pl, err := (*Store)(nil).Placements(context.Background())
	if err != nil || len(pl) != 0 {
		t.Fatalf("nil store: %v %v", pl, err)
	}
}
