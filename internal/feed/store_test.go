package feed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/guides"
	"github.com/brennanMKE/OpenCircuitSF/internal/testdb"
	"github.com/brennanMKE/OpenCircuitSF/internal/workshops"
)

const testBase = "https://site.test"

func testStore(t *testing.T) *Store {
	t.Helper()
	if testDBPool == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	return NewStore(testDBPool, testBase)
}

// baseTime is a per-test moment in 2099, so seeded items are the newest in
// the database and no two tests share a day.
func baseTime() time.Time {
	return time.Date(2099, 1, 1, 12, 0, 0, 0, pacific).Add(time.Duration(testdb.Unique()%100000) * 24 * time.Hour)
}

type gp struct {
	kind      string // "guide" (default) or "standalone"
	slug      string
	group     string
	channel   string
	body      string
	linkURL   string
	short     string
	status    string // default posted
	postedAt  time.Time
	remoteID  string // default "rid-<n>"; "-" for null
	remoteURL string
	hidden    bool
	// imagePath and imageAlt are a note's picture (#0780); "" for none.
	imagePath, imageAlt string
}

func seedGuidePost(t *testing.T, p gp) int64 {
	t.Helper()
	ctx := context.Background()
	if p.kind == "" {
		p.kind = "guide"
	}
	if p.status == "" {
		p.status = "posted"
	}
	n := testdb.Unique()
	var remoteID, remoteURL, posted, link, short, key, dest any
	if p.remoteID != "-" {
		if p.remoteID == "" {
			p.remoteID = fmt.Sprintf("rid-%d", n)
		}
		remoteID = p.remoteID
	}
	if p.remoteURL != "" {
		remoteURL = p.remoteURL
	}
	if p.status == "posted" {
		posted = p.postedAt
	}
	tracked := p.kind == "guide" || p.short != ""
	if p.linkURL != "" {
		link = p.linkURL
	}
	if p.short != "" {
		short, key = p.short, fmt.Sprintf("k%d", n)
	}
	if tracked {
		dest = fmt.Sprintf("https://dest.test/x?utm_source=x&n=%d", n)
	}
	var scheduled any
	if p.status == "scheduled" {
		scheduled = p.postedAt
	}
	var id int64
	err := testDBPool.QueryRow(ctx, `
		INSERT INTO guide_posts (kind, guide_slug, channel, body, link_url, tracked, destination_url,
		                         campaign_slug, short_link_key, short_url, status, scheduled_at, posted_at,
		                         remote_id, remote_url, last_error, post_group, feed_hidden, image_path, image_alt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'secret-campaign', $8, $9, $10, $11, $12, $13, $14, 'secret-error', $15, $16,
		        NULLIF($17, ''), NULLIF($18, ''))
		RETURNING id`,
		p.kind, p.slug, p.channel, p.body, link, tracked, dest, key, short, p.status, scheduled, posted,
		remoteID, remoteURL, p.group, p.hidden, p.imagePath, p.imageAlt).Scan(&id)
	if err != nil {
		t.Fatalf("seed guide post: %v", err)
	}
	t.Cleanup(func() { _, _ = testDBPool.Exec(context.Background(), `DELETE FROM guide_posts WHERE id = $1`, id) })
	return id
}

type seededEvent struct {
	slug       string
	outreachID int64
	workshopID int64
}

func seedEvent(t *testing.T, publish bool, cover, alt string) seededEvent {
	t.Helper()
	ctx := context.Background()
	ws := workshops.NewStore(testDBPool)
	w, err := ws.Create(ctx, workshops.CreateInput{Title: fmt.Sprintf("Feed Test Night %d", testdb.Unique())})
	if err != nil {
		t.Fatalf("create workshop: %v", err)
	}
	t.Cleanup(func() { _, _ = testDBPool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, w.ID) })
	if publish {
		var c, a any
		if cover != "" {
			c = cover
		}
		if alt != "" {
			a = alt
		}
		if _, err := testDBPool.Exec(ctx, `UPDATE workshops SET status = 'published', published_at = now(), cover_image = $2, cover_alt = $3 WHERE id = $1`, w.ID, c, a); err != nil {
			t.Fatalf("publish: %v", err)
		}
	}
	var oid int64
	if err := testDBPool.QueryRow(ctx, `INSERT INTO outreach (workshop_id, shortlinks_campaign_slug) VALUES ($1, 'secret-campaign') RETURNING id`, w.ID).Scan(&oid); err != nil {
		t.Fatalf("outreach: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testDBPool.Exec(context.Background(), `DELETE FROM outreach_posts WHERE outreach_id = $1`, oid)
		_, _ = testDBPool.Exec(context.Background(), `DELETE FROM outreach WHERE id = $1`, oid)
	})
	return seededEvent{slug: w.Slug, outreachID: oid, workshopID: w.ID}
}

func seedOutreachPost(t *testing.T, e seededEvent, channel, wave, body, short string, at time.Time, remoteURL string) {
	t.Helper()
	n := testdb.Unique()
	var s, k, ru any
	if short != "" {
		s, k = short, fmt.Sprintf("k%d", n)
	}
	if remoteURL != "" {
		ru = remoteURL
	}
	if _, err := testDBPool.Exec(context.Background(), `
		INSERT INTO outreach_posts (outreach_id, channel, wave, body, source_fingerprint, short_link_key, short_url,
		                            status, posted_at, remote_id, remote_url, last_error)
		VALUES ($1, $2, $3, $4, 'fp', $5, $6, 'posted', $7, $8, $9, 'secret-error')`,
		e.outreachID, channel, wave, body, k, s, at, fmt.Sprintf("rid-%d", n), ru); err != nil {
		t.Fatalf("seed outreach post: %v", err)
	}
}

func listAll(t *testing.T, s *Store, kind Kind) map[string]Item {
	t.Helper()
	items, err := s.List(context.Background(), nil, 50, kind)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	m := map[string]Item{}
	for _, it := range items {
		m[it.ID] = it
	}
	return m
}

func channelNames(it Item) []string {
	var out []string
	for _, c := range it.Channels {
		out = append(out, c.Name)
	}
	return out
}

func topic(t *testing.T, i int) guides.Guide {
	t.Helper()
	ts := guides.Topics()
	if len(ts) <= i {
		t.Skip("not enough topic guides")
	}
	return ts[i]
}

func newGroup() string { return fmt.Sprintf("grp-%d", testdb.Unique()) }

func TestListGroupsGuideRowsByPostGroup(t *testing.T) {
	s := testStore(t)
	g := topic(t, 0)
	at := baseTime()
	g1, g2 := newGroup(), newGroup()
	seedGuidePost(t, gp{slug: g.Slug, group: g1, channel: "bluesky", body: "b", short: "https://go.test/u/a1", postedAt: at, remoteURL: "https://bsky.app/1"})
	seedGuidePost(t, gp{slug: g.Slug, group: g1, channel: "mastodon", body: "m", short: "https://go.test/u/a2", postedAt: at.Add(time.Minute), remoteURL: "https://masto/1"})
	seedGuidePost(t, gp{slug: g.Slug, group: g2, channel: "bluesky", body: "b2", short: "https://go.test/u/a3", postedAt: at.Add(time.Hour), remoteURL: "https://bsky.app/2"})
	items := listAll(t, s, KindGuide)
	day := at.Format("2006-01-02")
	first, ok := items[g.Slug+"-"+day]
	if !ok {
		t.Fatalf("missing first item; got %v", keys(items))
	}
	if got := channelNames(first); !reflect.DeepEqual(got, []string{"bluesky", "mastodon"}) {
		t.Fatalf("channels %v", got)
	}
	if _, ok := items[g.Slug+"-"+day+"-2"]; !ok {
		t.Fatalf("missing second item; got %v", keys(items))
	}
}

func keys(m map[string]Item) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestListGroupsEventRowsByOutreachAndWave(t *testing.T) {
	s := testStore(t)
	e := seedEvent(t, true, "", "")
	at := baseTime()
	seedOutreachPost(t, e, "bluesky", "announce", "a", "", at, "https://bsky.app/e1")
	seedOutreachPost(t, e, "mastodon", "announce", "a", "", at, "https://masto/e1")
	seedOutreachPost(t, e, "bluesky", "reminder", "r", "", at.Add(time.Hour), "https://bsky.app/e2")
	items := listAll(t, s, KindEvent)
	ann, ok := items[e.slug+"-announce"]
	if !ok || len(ann.Channels) != 2 {
		t.Fatalf("announce: %+v (%v)", ann, keys(items))
	}
	if rem, ok := items[e.slug+"-reminder"]; !ok || len(rem.Channels) != 1 {
		t.Fatalf("reminder: %+v", rem)
	}
}

func TestListNewestFirstAndCursor(t *testing.T) {
	s := testStore(t)
	at := baseTime().Add(10 * 365 * 24 * time.Hour) // newer than every other test
	for i := 0; i < 3; i++ {
		seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: fmt.Sprintf("n%d", i), postedAt: at.Add(time.Duration(i) * time.Hour), remoteURL: "https://bsky.app/n"})
	}
	ctx := context.Background()
	page, err := s.List(ctx, nil, 2, KindNote)
	if err != nil || len(page) != 2 {
		t.Fatalf("page 1: %v %v", page, err)
	}
	if page[0].Text != "n2" || page[1].Text != "n1" {
		t.Fatalf("order: %q %q", page[0].Text, page[1].Text)
	}
	c := CursorAfter(page[1])
	next, err := s.List(ctx, &c, 2, KindNote)
	if err != nil || len(next) == 0 || next[0].Text != "n0" {
		t.Fatalf("page 2: %+v %v", next, err)
	}
}

func TestListKindFilter(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	g := topic(t, 0)
	e := seedEvent(t, true, "", "")
	seedOutreachPost(t, e, "bluesky", "announce", "a", "", at, "https://bsky.app/k1")
	seedGuidePost(t, gp{slug: g.Slug, group: newGroup(), channel: "bluesky", body: "g", short: "https://go.test/u/k", postedAt: at, remoteURL: "https://bsky.app/k2"})
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "n", postedAt: at, remoteURL: "https://bsky.app/k3"})
	for kind, id := range map[Kind]string{
		KindEvent: e.slug + "-announce",
		KindGuide: g.Slug + "-" + at.Format("2006-01-02"),
		KindNote:  "note-" + at.Format("2006-01-02-1504"),
	} {
		items := listAll(t, s, kind)
		if _, ok := items[id]; !ok {
			t.Errorf("%s: missing %s", kind, id)
		}
		for _, it := range items {
			if it.Kind != kind {
				t.Errorf("%s filter returned %s", kind, it.Kind)
			}
		}
	}
	if _, err := s.List(context.Background(), nil, 10, "bogus"); !errors.Is(err, ErrBadKind) {
		t.Fatalf("bad kind: %v", err)
	}
}

func TestListSkipsUnsentHiddenAndManualRows(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "sched", status: "scheduled", postedAt: at, remoteID: "-"})
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "noremote", postedAt: at.Add(time.Minute), remoteID: "-", remoteURL: "https://bsky.app/x"})
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "hidden", postedAt: at.Add(2 * time.Minute), remoteURL: "https://bsky.app/x", hidden: true})
	e := seedEvent(t, true, "", "")
	seedOutreachPost(t, e, "instagram", "announce", "manual", "", at.Add(3*time.Minute), "https://instagram.test/p")
	items := listAll(t, s, "")
	for _, it := range items {
		switch it.Text {
		case "sched", "noremote", "hidden", "manual":
			t.Errorf("listed %q", it.Text)
		}
	}
}

func TestListDropsEventNoLongerPublic(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	back := seedEvent(t, true, "", "")
	never := seedEvent(t, false, "", "")
	seedOutreachPost(t, back, "bluesky", "announce", "a", "", at, "https://bsky.app/p1")
	seedOutreachPost(t, never, "bluesky", "announce", "a", "", at, "https://bsky.app/p2")
	if _, ok := listAll(t, s, KindEvent)[back.slug+"-announce"]; !ok {
		t.Fatal("published event missing")
	}
	if _, err := testDBPool.Exec(context.Background(), `UPDATE workshops SET status = 'draft' WHERE id = $1`, back.workshopID); err != nil {
		t.Fatal(err)
	}
	items := listAll(t, s, KindEvent)
	for _, id := range []string{back.slug + "-announce", never.slug + "-announce"} {
		if _, ok := items[id]; ok {
			t.Errorf("listed %s", id)
		}
	}
}

func TestListDropsGuideOutsideCatalog(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	seedGuidePost(t, gp{slug: "no-such-guide-xyz", group: newGroup(), channel: "bluesky", body: "g", short: "https://go.test/u/c", postedAt: at, remoteURL: "https://bsky.app/c"})
	if _, ok := listAll(t, s, KindGuide)["no-such-guide-xyz-"+at.Format("2006-01-02")]; ok {
		t.Fatal("listed a guide outside the catalog")
	}
}

func TestListDropsDiscordOnlyItem(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "discord", body: "discord only", postedAt: at, remoteURL: "https://discord.com/channels/1/2/3"})
	g := newGroup()
	seedGuidePost(t, gp{kind: "standalone", group: g, channel: "discord", body: "both", postedAt: at.Add(time.Hour), remoteURL: "https://discord.com/channels/1/2/4"})
	seedGuidePost(t, gp{kind: "standalone", group: g, channel: "bluesky", body: "both", postedAt: at.Add(time.Hour), remoteURL: "https://bsky.app/d"})
	items := listAll(t, s, KindNote)
	if _, ok := items["note-"+at.Format("2006-01-02-1504")]; ok {
		t.Fatal("listed a Discord-only item")
	}
	it, ok := items["note-"+at.Add(time.Hour).Format("2006-01-02-1504")]
	if !ok || len(it.Channels) != 2 {
		t.Fatalf("mixed item: %+v", it)
	}
	for _, c := range it.Channels {
		if c.Name == "discord" && c.URL != nil {
			t.Fatalf("discord URL leaked: %s", *c.URL)
		}
		if c.Name == "bluesky" && (c.URL == nil || *c.URL != "https://bsky.app/d") {
			t.Fatalf("bluesky URL: %v", c.URL)
		}
	}
}

func TestListTakenDownChannelDropsOut(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	g := newGroup()
	b := seedGuidePost(t, gp{kind: "standalone", group: g, channel: "bluesky", body: "x", postedAt: at, remoteURL: "https://bsky.app/t"})
	m := seedGuidePost(t, gp{kind: "standalone", group: g, channel: "mastodon", body: "x", postedAt: at, remoteURL: "https://masto/t"})
	id := "note-" + at.Format("2006-01-02-1504")
	takeDown := func(pid int64) {
		if _, err := testDBPool.Exec(context.Background(), `UPDATE guide_posts SET status = 'draft', posted_at = NULL, remote_id = NULL WHERE id = $1`, pid); err != nil {
			t.Fatal(err)
		}
	}
	takeDown(m)
	it, ok := listAll(t, s, KindNote)[id]
	if !ok || !reflect.DeepEqual(channelNames(it), []string{"bluesky"}) {
		t.Fatalf("after one takedown: %+v", it)
	}
	takeDown(b)
	if _, ok := listAll(t, s, KindNote)[id]; ok {
		t.Fatal("item listed after both channels taken down")
	}
}

func TestListItemFields(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	g := topic(t, 0)

	// Guide: earliest posted_at, Mastodon text, short link line removed.
	short := "https://go.test/u/f1"
	gg := newGroup()
	seedGuidePost(t, gp{slug: g.Slug, group: gg, channel: "bluesky", body: "bsky copy\n\n" + short + "\n\n#solder", short: short, postedAt: at.Add(time.Minute), remoteURL: "https://bsky.app/f"})
	seedGuidePost(t, gp{slug: g.Slug, group: gg, channel: "mastodon", body: "masto copy\n\n" + short + "\n\n#Solder #sf", short: "https://go.test/u/f2", postedAt: at, remoteURL: "https://masto/f"})
	items := listAll(t, s, "")
	gi, ok := items[g.Slug+"-"+at.Format("2006-01-02")]
	if !ok {
		t.Fatalf("guide missing: %v", keys(items))
	}
	if !gi.PostedAt.Equal(at) || gi.PostedAt.Location().String() != "America/Los_Angeles" {
		t.Errorf("PostedAt %v", gi.PostedAt)
	}
	if gi.Text != "masto copy\n\n#Solder #sf" || !reflect.DeepEqual(gi.Hashtags, []string{"Solder", "sf"}) {
		t.Errorf("text %q tags %v", gi.Text, gi.Hashtags)
	}
	wantLink := &Link{URL: testBase + g.Path(), Title: g.Title, ImageURL: testBase + "/guides/" + g.Slug + "/thumb.jpg", ImageAlt: g.Title}
	if !reflect.DeepEqual(gi.Link, wantLink) {
		t.Errorf("guide link %+v", gi.Link)
	}

	// Events: cover only with alt; inline short link replaced by event URL.
	withCover := seedEvent(t, true, "/media/c.jpg", "A soldering iron")
	noAlt := seedEvent(t, true, "/media/c.jpg", "")
	eshort := "https://go.test/u/ev"
	seedOutreachPost(t, withCover, "mastodon", "announce", "sign up here: "+eshort+"\n\n#hack", eshort, at, "https://masto/e")
	seedOutreachPost(t, noAlt, "bluesky", "announce", "x", "", at, "https://bsky.app/e")
	items = listAll(t, s, KindEvent)
	ev := items[withCover.slug+"-announce"]
	if ev.Link == nil || ev.Link.URL != testBase+"/events/"+withCover.slug || ev.Link.ImageURL != testBase+"/media/c.jpg" || ev.Link.ImageAlt != "A soldering iron" {
		t.Errorf("event link %+v", ev.Link)
	}
	if ev.Text != "sign up here: "+testBase+"/events/"+withCover.slug+"\n\n#hack" {
		t.Errorf("event text %q", ev.Text)
	}
	if na := items[noAlt.slug+"-announce"]; na.Link == nil || na.Link.ImageURL != "" {
		t.Errorf("no-alt link %+v", na.Link)
	}

	// Notes: link title from host, no image; no link means nil.
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "thanks https://www.noisebridge.net/", linkURL: "https://www.noisebridge.net/", postedAt: at.Add(2 * time.Hour), remoteURL: "https://bsky.app/n1"})
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "plain", postedAt: at.Add(3 * time.Hour), remoteURL: "https://bsky.app/n2"})
	items = listAll(t, s, KindNote)
	n1 := items["note-"+at.Add(2*time.Hour).Format("2006-01-02-1504")]
	if !reflect.DeepEqual(n1.Link, &Link{URL: "https://www.noisebridge.net/", Title: "noisebridge.net"}) {
		t.Errorf("note link %+v", n1.Link)
	}
	if n2, ok := items["note-"+at.Add(3*time.Hour).Format("2006-01-02-1504")]; !ok || n2.Link != nil {
		t.Errorf("plain note %+v", n2)
	}
}

func TestListNoteImage(t *testing.T) {
	s := testStore(t)
	at := baseTime().Add(5 * time.Hour)
	g := topic(t, 0)
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "pic", postedAt: at, remoteURL: "https://bsky.app/i1", imagePath: "/media/n.png", imageAlt: "A board"})
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "pic and link", linkURL: "https://www.example.test/x", postedAt: at.Add(time.Hour), remoteURL: "https://bsky.app/i2", imagePath: "/media/m.jpg", imageAlt: "B"})
	seedGuidePost(t, gp{kind: "standalone", group: newGroup(), channel: "bluesky", body: "none", postedAt: at.Add(2 * time.Hour), remoteURL: "https://bsky.app/i3"})
	seedGuidePost(t, gp{slug: g.Slug, group: newGroup(), channel: "bluesky", body: "guide", short: "https://go.test/u/img4", postedAt: at.Add(3 * time.Hour), remoteURL: "https://bsky.app/i4"})
	ev := seedEvent(t, true, "/media/c.jpg", "Cover")
	seedOutreachPost(t, ev, "bluesky", "announce", "x", "", at, "https://bsky.app/i5")
	items := listAll(t, s, "")
	id := func(d time.Duration) string { return "note-" + at.Add(d).Format("2006-01-02-1504") }
	if got := items[id(0)].Image; !reflect.DeepEqual(got, &Image{URL: testBase + "/media/n.png", Alt: "A board"}) {
		t.Errorf("note image %+v", got)
	}
	both := items[id(time.Hour)]
	if !reflect.DeepEqual(both.Image, &Image{URL: testBase + "/media/m.jpg", Alt: "B"}) || both.Link == nil || both.Link.ImageURL != "" {
		t.Errorf("note with link: image %+v link %+v", both.Image, both.Link)
	}
	if none := items[id(2*time.Hour)]; none.Image != nil {
		t.Errorf("plain note image %+v", none.Image)
	}
	if gi := items[g.Slug+"-"+at.Add(3*time.Hour).Format("2006-01-02")]; gi.Image != nil {
		t.Errorf("guide image %+v", gi.Image)
	}
	if ei := items[ev.slug+"-announce"]; ei.ID == "" || ei.Image != nil {
		t.Errorf("event item %+v", ei)
	}
}

func jsonFields(t reflect.Type) []string {
	var out []string
	for i := 0; i < t.NumField(); i++ {
		out = append(out, strings.Split(t.Field(i).Tag.Get("json"), ",")[0])
	}
	sort.Strings(out)
	return out
}

func TestListLeaksNoPrivateData(t *testing.T) {
	s := testStore(t)
	at := baseTime()
	g := topic(t, 0)
	gg := newGroup()
	short := "https://go.test/u/leak1"
	id1 := seedGuidePost(t, gp{slug: g.Slug, group: gg, channel: "mastodon", body: "copy " + short + " more\n\n" + short, short: short, postedAt: at, remoteID: "secret-rid-1", remoteURL: "https://masto/l"})
	id2 := seedGuidePost(t, gp{slug: g.Slug, group: gg, channel: "discord", body: "copy", short: "https://go.test/u/leak2", postedAt: at, remoteID: "secret-rid-2", remoteURL: "https://discord.com/channels/111/222/333"})
	items := listAll(t, s, "")
	it, ok := items[g.Slug+"-"+at.Format("2006-01-02")]
	if !ok {
		t.Fatalf("missing item: %v", keys(items))
	}
	b, err := json.Marshal(it)
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, bad := range []string{"go.test", "leak1", "leak2", "secret-campaign", "secret-rid", "discord.com/channels", "secret-error", "utm_", gg, "dest.test"} {
		if strings.Contains(js, bad) {
			t.Errorf("JSON contains %q: %s", bad, js)
		}
	}
	if want := g.Slug + "-" + at.Format("2006-01-02"); it.ID != want {
		t.Errorf("id %q, want %q", it.ID, want)
	}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case float64:
			t.Errorf("JSON carries a number %v: %s", x, js)
		case map[string]any:
			for _, e := range x {
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	var decoded any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	walk(decoded)
	_, _ = id1, id2
	for typ, want := range map[reflect.Type][]string{
		reflect.TypeOf(Item{}):    {"channels", "hashtags", "id", "image", "kind", "link", "posted_at", "text"},
		reflect.TypeOf(Image{}):   {"alt", "url"},
		reflect.TypeOf(Link{}):    {"image_alt", "image_url", "title", "url"},
		reflect.TypeOf(Channel{}): {"label", "name", "url"},
	} {
		if got := jsonFields(typ); !reflect.DeepEqual(got, want) {
			t.Errorf("%s fields %v, want %v: revisit this test before adding a field", typ.Name(), got, want)
		}
	}
}
