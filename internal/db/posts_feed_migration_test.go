package db

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestMigration000061BackfillsPostGroup (#0744) runs the posts-feed
// migration's down then up SQL inside a transaction that is rolled back, with
// rows seeded in between, and checks the backfill: rows sharing (kind,
// guide_slug, campaign_slug, scheduled_at) share a post_group, every other
// row gets one of its own, feed_hidden starts false, and a new row without a
// post_group gets the column default.
func TestMigration000061BackfillsPostGroup(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping live DB integration test")
	}
	_, thisFile, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations")
	up, err := os.ReadFile(filepath.Join(dir, "000061_posts_feed.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile(filepath.Join(dir, "000061_posts_feed.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.Exec(ctx, string(down))
	must(err)

	ins := func(kind, slug, channel, campaign, status string, at *time.Time) int64 {
		t.Helper()
		tracked := kind == "guide"
		var dest any
		if tracked {
			dest = "https://dest.test/0744-" + channel + "-" + campaign + "-" + status
			if at != nil {
				dest = dest.(string) + at.Format("150405")
			}
		}
		var key, short any
		if tracked && status != "draft" {
			key = "k0744" + channel + campaign
			if at != nil {
				key = key.(string) + at.Format("150405")
			}
			short = "https://go.test/u/" + key.(string)
		}
		var id int64
		must(tx.QueryRow(ctx, `INSERT INTO guide_posts (kind, guide_slug, channel, body, tracked, destination_url, campaign_slug, status, scheduled_at, short_link_key, short_url)
			VALUES ($1, $2, $3, 'b', $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
			kind, slug, channel, tracked, dest, campaign, status, at, key, short).Scan(&id))
		return id
	}
	t1 := time.Date(2099, 5, 1, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	pairA := ins("guide", "zz-0744", "bluesky", "zz-0744", "scheduled", &t1)
	pairB := ins("guide", "zz-0744", "mastodon", "zz-0744", "scheduled", &t1)
	other := ins("guide", "zz-0744", "bluesky", "zz-0744", "scheduled", &t2)
	draft := ins("guide", "zz-0744", "mastodon", "zz-0744", "draft", nil)
	soloA := ins("standalone", "", "bluesky", "zz-0744-s", "scheduled", &t1)
	soloB := ins("standalone", "", "mastodon", "zz-0744-s", "scheduled", &t1)

	_, err = tx.Exec(ctx, string(up))
	must(err)

	grp := func(id int64) string {
		t.Helper()
		var g string
		var hidden bool
		must(tx.QueryRow(ctx, `SELECT post_group, feed_hidden FROM guide_posts WHERE id = $1`, id).Scan(&g, &hidden))
		if hidden {
			t.Errorf("row %d feed_hidden true", id)
		}
		return g
	}
	if a, b := grp(pairA), grp(pairB); a != b || a == "" {
		t.Errorf("pair groups %q %q", a, b)
	}
	if a, b := grp(soloA), grp(soloB); a != b || a == "" {
		t.Errorf("standalone pair groups %q %q", a, b)
	}
	seen := map[string]bool{grp(pairA): true, grp(soloA): true}
	for _, id := range []int64{other, draft} {
		g := grp(id)
		if seen[g] {
			t.Errorf("row %d shares group %q", id, g)
		}
		seen[g] = true
	}
	fresh := ins("standalone", "", "bluesky", "zz-0744-f", "draft", nil)
	if g := grp(fresh); g == "" || seen[g] {
		t.Errorf("default group %q", g)
	}
	var hidden bool
	must(tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'outreach_posts' AND column_name = 'feed_hidden')`).Scan(&hidden))
	if !hidden {
		t.Error("outreach_posts.feed_hidden missing")
	}
}
