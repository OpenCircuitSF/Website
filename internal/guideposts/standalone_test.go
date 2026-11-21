package guideposts

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
	"github.com/brennanMKE/OpenCircuitSF/internal/shortlinks"
)

// Standalone posts (#0738). Publishing is proved against the httptest fakes
// in publisher_test.go and minting against fakeShortLinks; nothing reaches a
// real platform or ShortLinks.

const testLink = "https://example.test/news?ref=x"

// standalone makes a standalone draft and removes it, and its queue rows, on
// cleanup.
func standalone(t *testing.T, s *Store, channel, body, link string, tracked bool, campaign string) Post {
	t.Helper()
	p, err := s.CreateStandalone(context.Background(), channel, body, link, tracked, campaign, time.Now())
	if err != nil {
		t.Fatalf("CreateStandalone: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = s.pool.Exec(ctx, `DELETE FROM outbound_queue WHERE recipient = $1`, Recipient(p.ID))
		_, _ = s.pool.Exec(ctx, `DELETE FROM guide_posts WHERE id = $1`, p.ID)
	})
	return p
}

func TestStandaloneBody(t *testing.T) {
	cases := []struct {
		name, body, link string
		tracked          bool
		want             string
		err              error
	}{
		{"tracked keeps token", "Hi {link} #sanfrancisco", testLink, true, "Hi {link} #sanfrancisco", nil},
		{"tracked appends token", "Hi there", testLink, true, "Hi there\n\n{link}", nil},
		{"untracked fills token", "Hi {link}", testLink, false, "Hi " + testLink, nil},
		{"untracked appends url", "Hi there\n", testLink, false, "Hi there\n\n" + testLink, nil},
		{"untracked url already in body", "See " + testLink, testLink, false, "See " + testLink, nil},
		{"no link", "Thanks all! #sanfrancisco", "", false, "Thanks all! #sanfrancisco", nil},
		{"no link with token", "Thanks {link}", "", false, "", ErrTokenWithoutLink},
	}
	for _, c := range cases {
		got, err := StandaloneBody(c.body, c.link, c.tracked)
		if !errors.Is(err, c.err) || got != c.want {
			t.Errorf("%s: got %q, %v; want %q, %v", c.name, got, err, c.want, c.err)
		}
	}
	var be *BodyError
	if _, err := StandaloneBody("  ", testLink, true); !errors.As(err, &be) {
		t.Errorf("empty body: %v, want a BodyError", err)
	}
}

func TestStandaloneDestinationURL(t *testing.T) {
	ch := mustChannel(t, "bluesky")
	got := StandaloneDestinationURL("https://example.test/p?a=1&utm_source=old", ch, 42)
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Host != "example.test" || u.Path != "/p" || q.Get("a") != "1" ||
		q.Get("utm_source") != ch.UTMSource || len(q["utm_source"]) != 1 ||
		q.Get("utm_medium") != "social" || q.Get("utm_campaign") != "posts" || q.Get("utm_content") != "sp42" {
		t.Errorf("destination = %s", got)
	}
}

func TestNormalizeLinkURL(t *testing.T) {
	for _, ok := range []string{"https://example.test/a", " http://example.test ", "https://example.test/p?q=1#f"} {
		if _, err := NormalizeLinkURL(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "ftp://example.test/x", "/relative", "example.test/x", "https://exa mple.test", "https://example.test/a\tb", "https:///nohost", "https://" + strings.Repeat("a", 2050)} {
		if _, err := NormalizeLinkURL(bad); !errors.Is(err, ErrBadLinkURL) {
			t.Errorf("%q: %v, want ErrBadLinkURL", bad, err)
		}
	}
}

func TestStandaloneTitle(t *testing.T) {
	if got := StandaloneTitle("\n\n  First line here  \nsecond"); got != "First line here" {
		t.Errorf("got %q", got)
	}
	long := strings.Repeat("é", 70)
	if got := StandaloneTitle(long); got != strings.Repeat("é", 60)+"…" {
		t.Errorf("long = %q", got)
	}
	if got := StandaloneTitle(""); got != "" {
		t.Errorf("empty = %q", got)
	}
}

func TestCreateStandaloneTracked(t *testing.T) {
	s := newTestStore(t)
	p := standalone(t, s, "mastodon", "News! {link} #sanfrancisco", testLink, true, "")
	if p.Kind != KindStandalone || !p.Tracked || p.GuideSlug != "" || p.LinkURL == nil || *p.LinkURL != testLink {
		t.Fatalf("post = %+v", p)
	}
	if p.Body != "News! {link} #sanfrancisco" {
		t.Errorf("body = %q", p.Body)
	}
	if p.DestinationURL == nil || *p.DestinationURL != StandaloneDestinationURL(testLink, mustChannel(t, "mastodon"), p.ID) ||
		!strings.Contains(*p.DestinationURL, "utm_content=sp") {
		t.Errorf("destination = %v", p.DestinationURL)
	}
}

func TestCreateStandaloneUntrackedPutsLinkInBody(t *testing.T) {
	s := newTestStore(t)
	p := standalone(t, s, "bluesky", "Look at this", testLink, false, "")
	if p.Tracked || p.DestinationURL != nil || p.Body != "Look at this\n\n"+testLink {
		t.Errorf("post = %+v", p)
	}
}

func TestCreateStandaloneNoLink(t *testing.T) {
	s := newTestStore(t)
	// tracked true without a link is forced to untracked.
	p := standalone(t, s, "bluesky", "Thanks, everyone! #sanfrancisco", "", true, "")
	if p.Tracked || p.LinkURL != nil || p.DestinationURL != nil || p.Body != "Thanks, everyone! #sanfrancisco" {
		t.Errorf("post = %+v", p)
	}
}

func TestCreateStandaloneRejectsTokenWithoutLink(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.CreateStandalone(context.Background(), "bluesky", "See {link}", "", false, "", time.Now()); !errors.Is(err, ErrTokenWithoutLink) {
		t.Errorf("err = %v", err)
	}
}

func TestCreateStandaloneRejectsBadLinkURL(t *testing.T) {
	s := newTestStore(t)
	for _, bad := range []string{"ftp://example.test/x", "/news", "https://exa mple.test"} {
		if _, err := s.CreateStandalone(context.Background(), "bluesky", "Hi", bad, true, "", time.Now()); !errors.Is(err, ErrBadLinkURL) {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

func TestCreateStandaloneDefaultCampaign(t *testing.T) {
	s := newTestStore(t)
	// 2026-12-01 03:00 UTC is still November in Pacific.
	now := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	p, err := s.CreateStandalone(context.Background(), "bluesky", "Hi", "", false, "", now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(context.Background(), `DELETE FROM guide_posts WHERE id = $1`, p.ID) })
	if p.CampaignSlug != "posts-2026-11" {
		t.Errorf("campaign = %q, want posts-2026-11", p.CampaignSlug)
	}
	if _, err := s.CreateStandalone(context.Background(), "bluesky", "Hi", "", false, "Bad Slug", now); !errors.Is(err, ErrBadCampaignSlug) {
		t.Errorf("bad campaign: %v", err)
	}
}

func TestCreateStandaloneTooLongCountsLinkAndHashtags(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	// 300 graphemes of text alone fits Bluesky; the link and tag line do not.
	text := strings.Repeat("a", 280)
	if _, err := s.CreateStandalone(ctx, "bluesky", text, "", false, "", time.Now()); err != nil {
		t.Fatalf("plain 280 chars: %v", err)
	}
	_, _ = s.pool.Exec(ctx, `DELETE FROM guide_posts WHERE kind = 'standalone' AND body = $1`, text)
	var be *BodyError
	if _, err := s.CreateStandalone(ctx, "bluesky", text+" {link}", testLink, true, "", time.Now()); !errors.As(err, &be) {
		t.Errorf("tracked link over the limit: %v", err)
	}
	if _, err := s.CreateStandalone(ctx, "bluesky", text+"\n\n#electronics #sanfrancisco", "", false, "", time.Now()); !errors.As(err, &be) {
		t.Errorf("hashtags over the limit: %v", err)
	}
}

func TestScheduleUntrackedStandaloneWithoutShortLink(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	for _, link := range []string{testLink, ""} {
		p := standalone(t, s, "mastodon", "Hello", link, false, "")
		got, err := s.Schedule(ctx, p.ID, time.Now().Add(time.Hour))
		if err != nil || got.Status != "scheduled" {
			t.Fatalf("link %q: %+v, %v", link, got, err)
		}
		if got, _, err := s.QueueNow(ctx, p.ID); err != nil || got.Status != "queued" {
			t.Errorf("queue now: %+v, %v", got, err)
		}
	}
	// A tracked standalone post still needs its short link.
	tr := standalone(t, s, "mastodon", "Hello {link}", testLink, true, "")
	if _, err := s.Schedule(ctx, tr.ID, time.Now().Add(time.Hour)); !errors.Is(err, ErrNoLink) {
		t.Errorf("tracked without link: %v", err)
	}
}

func TestUpdateBodyUntrackedStandalone(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	p := standalone(t, s, "mastodon", "Hello", testLink, false, "")
	got, err := s.UpdateBody(ctx, p.ID, "New text {link}")
	if err != nil || got.Body != "New text "+testLink {
		t.Errorf("token fill: %q, %v", got.Body, err)
	}
	// The link is free text, so dropping it is allowed.
	if got, err := s.UpdateBody(ctx, p.ID, "No link now"); err != nil || got.Body != "No link now" {
		t.Errorf("drop link: %q, %v", got.Body, err)
	}
	n := standalone(t, s, "mastodon", "Hello", "", false, "")
	if _, err := s.UpdateBody(ctx, n.ID, "Hi {link}"); !errors.Is(err, ErrTokenWithoutLink) {
		t.Errorf("token on no-link post: %v", err)
	}
}

func TestPromoteDueQueuesStandalone(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	p := standalone(t, s, "mastodon", "Hello", "", false, "")
	if _, err := s.Schedule(ctx, p.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE guide_posts SET scheduled_at = now() - interval '1 minute' WHERE id = $1`, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PromoteDue(ctx, 100); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, p.ID)
	if got.Status != "queued" || got.LastError != nil || queueRows(t, s, p.ID) != 1 {
		t.Errorf("post = %+v, %d queue rows", got, queueRows(t, s, p.ID))
	}
}

func TestCopyAsDraftStandalone(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	s.now = func() time.Time { return time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC) }
	src := standalone(t, s, "mastodon", "Hello {link}", testLink, true, "posts-2026-11")
	short := "https://go.example.test/u/sp" + time.Now().Format("150405.000000")
	if _, _, err := s.SetLink(ctx, src.ID, "k"+time.Now().Format("150405.000000"), short, src.CampaignSlug); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.QueueNow(ctx, src.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MarkRemotePosted(ctx, src.ID, "r", "u", time.Now()); err != nil {
		t.Fatal(err)
	}
	cp, err := s.CopyAsDraft(ctx, src.ID, testBase, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(context.Background(), `DELETE FROM guide_posts WHERE id = $1`, cp.ID) })
	if cp.Kind != KindStandalone || !cp.Tracked || cp.LinkURL == nil || *cp.LinkURL != testLink ||
		cp.Body != "Hello {link}" || cp.CampaignSlug != "posts-2027-01" || cp.ShortURL != nil {
		t.Errorf("copy = %+v", cp)
	}
}

func TestGuidePostsKindShapeConstraint(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	stmts := map[string]string{
		"guide row with empty slug": `INSERT INTO guide_posts (guide_slug, channel, body, destination_url, campaign_slug)
			VALUES ('', 'bluesky', 'x', 'https://x.test/kind-shape-1', 'c')`,
		"standalone row with a slug": `INSERT INTO guide_posts (kind, guide_slug, channel, body, tracked, campaign_slug)
			VALUES ('standalone', 'baud-rate', 'bluesky', 'x', false, 'c')`,
		"untracked row with a short link key": `INSERT INTO guide_posts (kind, guide_slug, channel, body, tracked, campaign_slug, short_link_key, short_url)
			VALUES ('standalone', '', 'bluesky', 'x', false, 'c', 'kshape', 'https://go.test/u/kshape')`,
	}
	for name, q := range stmts {
		if _, err := s.pool.Exec(ctx, q); err == nil {
			_, _ = s.pool.Exec(ctx, `DELETE FROM guide_posts WHERE destination_url = 'https://x.test/kind-shape-1' OR short_link_key = 'kshape' OR (kind = 'standalone' AND guide_slug <> '')`)
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestLinkerEnsureStandaloneTracked(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	fake := newFakeShortLinks()
	rec := &recordingLinker{fakeShortLinks: fake}
	p := standalone(t, s, "bluesky", "Hi {link}", testLink, true, "posts-2026-11")
	got, minted, err := NewLinker(s, rec).Ensure(ctx, p.ID)
	if err != nil || !minted || got.ShortURL == nil || !strings.Contains(got.Body, *got.ShortURL) {
		t.Fatalf("ensure: %+v, %v, %v", got, minted, err)
	}
	if rec.camp.Description != "Standalone social posts" || rec.camp.DefaultUTMCampaign != "posts" {
		t.Errorf("campaign request = %+v", rec.camp)
	}
	if rec.link.UTMCampaign != "posts" || rec.link.UTMContent != StandaloneRef(p.ID) || rec.link.DestinationURL != *p.DestinationURL ||
		!strings.HasPrefix(rec.link.Title, "Standalone Bluesky post ") {
		t.Errorf("link request = %+v", rec.link)
	}
}

func TestLinkerEnsureUntrackedIsNoOp(t *testing.T) {
	s := newTestStore(t)
	fake := newFakeShortLinks()
	p := standalone(t, s, "bluesky", "Hi", testLink, false, "")
	got, minted, err := NewLinker(s, fake).Ensure(context.Background(), p.ID)
	if err != nil || minted || got.ShortURL != nil || fake.creates != 0 {
		t.Errorf("ensure: %+v, %v, %v, %d creates", got, minted, err, fake.creates)
	}
}

// recordingLinker records the campaign and link requests it forwards.
type recordingLinker struct {
	*fakeShortLinks
	camp shortlinks.CreateCampaignRequest
	link shortlinks.CreateLinkRequest
}

func (r *recordingLinker) EnsureCampaign(ctx context.Context, slug string, req shortlinks.CreateCampaignRequest) (*shortlinks.Campaign, error) {
	r.camp = req
	return r.fakeShortLinks.EnsureCampaign(ctx, slug, req)
}

func (r *recordingLinker) CreateLink(ctx context.Context, req shortlinks.CreateLinkRequest) (*shortlinks.Link, error) {
	r.link = req
	return r.fakeShortLinks.CreateLink(ctx, req)
}

// queuedStandalone makes a standalone post and queues it.
func queuedStandalone(t *testing.T, s *Store, channel, body, link string, tracked bool) Post {
	t.Helper()
	p := standalone(t, s, channel, body, link, tracked, "")
	if tracked {
		key := "sk" + time.Now().Format("150405.000000000")
		if _, _, err := s.SetLink(context.Background(), p.ID, key, "https://go.example.test/u/"+key, p.CampaignSlug); err != nil {
			t.Fatal(err)
		}
	}
	p, _, err := s.QueueNow(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPublisherStandaloneBlueskyHasNoEmbed(t *testing.T) {
	s := newTestStore(t)
	bsky := newFakeBsky(t)
	cardCalls := 0
	pub := newTestPublisher(t, s, bsky, nil, func(string) ([]byte, string, error) { cardCalls++; return tinyPNG, "image/png", nil })
	p := queuedStandalone(t, s, "bluesky", "Look {link}", testLink, false)
	runPass(t, pub)
	got, _ := s.Get(context.Background(), p.ID)
	if got.Status != "posted" || len(bsky.created) != 1 {
		t.Fatalf("post = %+v, %d records", got, len(bsky.created))
	}
	var rec struct {
		Record map[string]json.RawMessage `json:"record"`
	}
	if err := json.Unmarshal([]byte(bsky.created[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if _, has := rec.Record["embed"]; has || cardCalls != 0 || bsky.hits("/xrpc/com.atproto.repo.uploadBlob") != 0 {
		t.Errorf("record = %s, card calls %d", bsky.created[0], cardCalls)
	}
	if !strings.Contains(string(rec.Record["facets"]), testLink) {
		t.Errorf("the URL is not a link facet: %s", bsky.created[0])
	}
}

func TestPublisherStandaloneUntrackedMastodonSkipsAdoption(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	masto := newFakeMasto(t)
	pub := newTestPublisher(t, s, nil, masto, nil)
	p := queuedStandalone(t, s, "mastodon", "No link here", "", false)
	// A prior attempt of unknown outcome; an identical earlier status exists.
	masto.statuses = []string{p.Body}
	if _, err := s.pool.Exec(ctx, `UPDATE outbound_queue SET attempts = 1 WHERE recipient = $1`, Recipient(p.ID)); err != nil {
		t.Fatal(err)
	}
	runPass(t, pub)
	got, _ := s.Get(ctx, p.ID)
	if got.Status != "posted" || masto.postCount() != 1 || len(masto.keys) != 1 || masto.keys[0] != MastodonIdempotencyKey(p.ID, p.AttemptGeneration) {
		t.Errorf("post = %+v, POSTs %d, keys %v", got, masto.postCount(), masto.keys)
	}
}

func TestPublisherStandaloneTrackedPosts(t *testing.T) {
	s := newTestStore(t)
	masto := newFakeMasto(t)
	pub := newTestPublisher(t, s, nil, masto, nil)
	p := queuedStandalone(t, s, "mastodon", "News {link}", testLink, true)
	runPass(t, pub)
	got, _ := s.Get(context.Background(), p.ID)
	if got.Status != "posted" || masto.postCount() != 1 || !strings.Contains(masto.statuses[0], *got.ShortURL) {
		t.Errorf("post = %+v, statuses %v", got, masto.statuses)
	}
}

func TestEngagementWindowPostsGuideAndStandalone(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Microsecond)
	tag := now.Format("150405.000000000")
	g := postedGuide(t, s, "bluesky", "at://guide/win"+tag, now.Add(-2*time.Hour))
	sp := standalone(t, s, "mastodon", "Thank you, Noisebridge!\nmore", "", false, "")
	if _, err := s.pool.Exec(ctx, `UPDATE guide_posts SET status = 'posted', posted_at = $2, remote_id = $3 WHERE id = $1`,
		sp.ID, now.Add(-time.Hour), "sa"+tag); err != nil {
		t.Fatal(err)
	}
	since, until := now.Add(-90*time.Minute), now
	before, inside := since.Add(-time.Minute), now.Add(-time.Minute)
	for _, r := range []struct {
		id int64
		at time.Time
		c  outreach.Counts
	}{
		{g.ID, before, outreach.Counts{Likes: 1}},
		{g.ID, inside, outreach.Counts{Likes: 3, Reposts: 1}},
		{sp.ID, inside, outreach.Counts{Likes: 2}},
	} {
		if err := s.RecordEngagement(ctx, r.id, r.at, r.c); err != nil {
			t.Fatal(err)
		}
	}
	rows, asOf, err := s.EngagementWindowPosts(ctx, since, until)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]outreach.PostDelta{}
	for _, d := range rows {
		byID[d.PostID] = d
	}
	if d := byID[g.ID]; d.Kind != KindGuide || d.Title == "" || d.Delta != (outreach.Counts{Likes: 2, Reposts: 1}) {
		t.Errorf("guide row = %+v", d)
	}
	if d := byID[sp.ID]; d.Kind != KindStandalone || d.Title != "Thank you, Noisebridge!" || d.Delta != (outreach.Counts{Likes: 2}) || d.Channel != "mastodon" {
		t.Errorf("standalone row = %+v", d)
	}
	if asOf == nil || asOf.Before(inside) {
		t.Errorf("DataAsOf = %v, want at least %v", asOf, inside)
	}
}
