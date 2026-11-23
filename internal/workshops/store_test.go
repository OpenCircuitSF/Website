package workshops

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/OpenCircuitSF/internal/testdb"
	"github.com/brennanMKE/OpenCircuitSF/internal/venues"
)

// seedInterest inserts a throwaway interests row for workshop_interests
// linking tests, scoped with a "zz-test-" slug and cleaned up via
// t.Cleanup — never a literal/seeded id, per AGENTS.md §8b.
func seedInterest(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	slug := fmt.Sprintf("zz-test-workshop-interest-%d", testdb.Unique())
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO interests (slug, name) VALUES ($1, $2) RETURNING id`,
		slug, "Test Interest",
	).Scan(&id); err != nil {
		t.Fatalf("seed interest: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM interests WHERE id = $1`, id)
	})
	return id
}

func uniqueTitle(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("Test Workshop %d", testdb.Unique())
}

func TestSlugify(t *testing.T) {
	cases := []struct {
		title string
		want  string
	}{
		{"Soldering Basics", "soldering-basics"},
		{"  Leading/Trailing Spaces  ", "leading-trailing-spaces"},
		{"C++ for Microcontrollers!", "c-for-microcontrollers"},
		{"3D Printing 101", "3d-printing-101"},
		{"!!!", "workshop"},
		{"", "workshop"},
	}
	for _, c := range cases {
		got := slugify(c.title)
		if got != c.want {
			t.Errorf("slugify(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

// TestCreate_SlugCollisionGetsDistinctSuffix is #0051's binding
// carried-in acceptance criterion from #0050's review: two workshops
// sharing a title must get distinct slugs, the second via a numeric
// collision suffix.
func TestCreate_SlugCollisionGetsDistinctSuffix(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	title := uniqueTitle(t)
	wantBase := slugify(title)

	first, err := store.Create(ctx, CreateInput{Title: title})
	if err != nil {
		t.Fatalf("Create (first): %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, first.ID) })
	if first.Slug != wantBase {
		t.Fatalf("first.Slug = %q, want %q", first.Slug, wantBase)
	}

	second, err := store.Create(ctx, CreateInput{Title: title})
	if err != nil {
		t.Fatalf("Create (second): %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, second.ID) })
	wantSecond := wantBase + "-2"
	if second.Slug != wantSecond {
		t.Fatalf("second.Slug = %q, want %q", second.Slug, wantSecond)
	}
	if second.Slug == first.Slug {
		t.Fatalf("second workshop got the same slug as the first: %q", second.Slug)
	}

	// A third with the same title takes the next suffix, proving the
	// collision loop keeps advancing rather than getting stuck retrying "-2".
	third, err := store.Create(ctx, CreateInput{Title: title})
	if err != nil {
		t.Fatalf("Create (third): %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, third.ID) })
	if third.Slug != wantBase+"-3" {
		t.Fatalf("third.Slug = %q, want %q", third.Slug, wantBase+"-3")
	}
}

func TestCreate_EmptyTitleRejected(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	_, err := store.Create(context.Background(), CreateInput{Title: "   "})
	if !errors.Is(err, ErrTitleRequired) {
		t.Fatalf("Create with blank title: err = %v, want ErrTitleRequired", err)
	}
}

func TestCreate_WithInterests(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	i1 := seedInterest(t, pool)
	i2 := seedInterest(t, pool)

	w, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), InterestIDs: []int64{i1, i2, i1}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, w.ID) })

	if len(w.InterestIDs) != 2 {
		t.Fatalf("InterestIDs = %v, want 2 deduped ids", w.InterestIDs)
	}

	reloaded, err := store.GetByID(ctx, w.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if len(reloaded.InterestIDs) != 2 {
		t.Fatalf("reloaded.InterestIDs = %v, want 2", reloaded.InterestIDs)
	}
	if w.Status != StatusDraft {
		t.Fatalf("new workshop Status = %q, want %q", w.Status, StatusDraft)
	}
}

// TestCreate_UnknownInterestRejected is #0134's atomicity acceptance
// criterion, proved the way the #0051 reviewer proved the bug: call Create
// with an unknown interest id, assert the error, then assert count(*) = 0
// for the slug it would have taken — no ghost workshop row left behind, and
// the slug is free for a subsequent real Create to claim.
func TestCreate_UnknownInterestRejected(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	title := uniqueTitle(t)
	wantSlug := slugify(title)

	_, err := store.Create(ctx, CreateInput{Title: title, InterestIDs: []int64{999999999}})
	if !errors.Is(err, ErrInterestNotFound) {
		t.Fatalf("Create with unknown interest id: err = %v, want ErrInterestNotFound", err)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workshops WHERE slug = $1`, wantSlug).Scan(&count); err != nil {
		t.Fatalf("counting workshops with slug %q: %v", wantSlug, err)
	}
	if count != 0 {
		t.Fatalf("count(*) for slug %q = %d, want 0 (ghost row left behind by a non-atomic Create)", wantSlug, count)
	}

	// The slug must also be free for a real, valid Create to claim — proof
	// that nothing (not even a half-committed row) survived to squat on it.
	recovered, err := store.Create(ctx, CreateInput{Title: title})
	if err != nil {
		t.Fatalf("Create after the failed attempt: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, recovered.ID) })
	if recovered.Slug != wantSlug {
		t.Fatalf("recovered.Slug = %q, want %q (the base slug, unclaimed)", recovered.Slug, wantSlug)
	}
}

func createTestWorkshop(t *testing.T, store *Store, title string) Workshop {
	t.Helper()
	w, err := store.Create(context.Background(), CreateInput{Title: title})
	if err != nil {
		t.Fatalf("seed workshop %q: %v", title, err)
	}
	t.Cleanup(func() { _, _ = store.pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, w.ID) })
	return w
}

// TestUpdate_PublishStampsPublishedAt covers the first half of #0051's own
// acceptance criterion "Publish and unpublish transitions stamp
// published_at".
func TestUpdate_PublishStampsPublishedAt(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	w := createTestWorkshop(t, store, uniqueTitle(t))
	if w.PublishedAt != nil {
		t.Fatalf("freshly created workshop PublishedAt = %v, want nil", w.PublishedAt)
	}

	updated, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusPublished})
	if err != nil {
		t.Fatalf("Update to published: %v", err)
	}
	if updated.PublishedAt == nil {
		t.Fatalf("PublishedAt is nil after publishing, want a timestamp")
	}
	if updated.Status != StatusPublished {
		t.Fatalf("Status = %q, want %q", updated.Status, StatusPublished)
	}
}

// TestUpdate_UnpublishClearsPublishedAt covers the second half of the same
// criterion: published -> draft clears published_at back to NULL.
func TestUpdate_UnpublishClearsPublishedAt(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	w := createTestWorkshop(t, store, uniqueTitle(t))
	published, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusPublished})
	if err != nil {
		t.Fatalf("Update to published: %v", err)
	}
	if published.PublishedAt == nil {
		t.Fatalf("PublishedAt is nil after publishing")
	}

	unpublished, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusDraft})
	if err != nil {
		t.Fatalf("Update to draft (unpublish): %v", err)
	}
	if unpublished.PublishedAt != nil {
		t.Fatalf("PublishedAt = %v after unpublishing, want nil", unpublished.PublishedAt)
	}
}

// TestUpdate_CancelPreservesPublishedAt: a published -> canceled transition
// leaves published_at untouched (the package doc comment's documented
// design choice — cancel is not unpublish).
func TestUpdate_CancelPreservesPublishedAt(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	w := createTestWorkshop(t, store, uniqueTitle(t))
	published, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusPublished})
	if err != nil {
		t.Fatalf("Update to published: %v", err)
	}
	if published.PublishedAt == nil {
		t.Fatalf("PublishedAt is nil after publishing")
	}

	canceled, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusCanceled})
	if err != nil {
		t.Fatalf("Update to canceled: %v", err)
	}
	if canceled.Status != StatusCanceled {
		t.Fatalf("Status = %q, want %q", canceled.Status, StatusCanceled)
	}
	if canceled.PublishedAt == nil {
		t.Fatalf("PublishedAt cleared on cancel, want it preserved")
	}
	if !canceled.PublishedAt.Equal(*published.PublishedAt) {
		t.Fatalf("PublishedAt changed on cancel: got %v, want unchanged %v", canceled.PublishedAt, published.PublishedAt)
	}
}

func TestUpdate_UnknownStatusRejected(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	w := createTestWorkshop(t, store, uniqueTitle(t))
	_, err := store.Update(context.Background(), w.ID, UpdateInput{Title: w.Title, Status: "bogus"})
	if !errors.Is(err, ErrUnknownStatus) {
		t.Fatalf("Update with unknown status: err = %v, want ErrUnknownStatus", err)
	}
}

func TestUpdate_NotFound(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	_, err := store.Update(context.Background(), 999999999, UpdateInput{Title: "x", Status: StatusDraft})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update nonexistent id: err = %v, want ErrNotFound", err)
	}
}

func TestGetByID_NotFound(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	_, err := store.GetByID(context.Background(), 999999999)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByID nonexistent id: err = %v, want ErrNotFound", err)
	}
}

func TestGetBySlug_NotFound(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	_, err := store.GetBySlug(context.Background(), "zz-does-not-exist")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetBySlug nonexistent slug: err = %v, want ErrNotFound", err)
	}
}

// TestListVisible_SplitsUpcomingAndPast is #0051's own acceptance
// criterion, widened by #0135: GET /api/workshops (backed by ListVisible)
// splits published-or-canceled workshops into upcoming and past, and
// excludes draft entirely.
func TestListVisible_SplitsUpcomingAndPast(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	now := time.Now().UTC()

	future := now.Add(48 * time.Hour)
	past := now.Add(-48 * time.Hour)

	mk := func(title string, startsAt *time.Time, status string) Workshop {
		w, err := store.Create(ctx, CreateInput{Title: title, StartsAt: startsAt})
		if err != nil {
			t.Fatalf("seed %q: %v", title, err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, w.ID) })
		switch status {
		case StatusDraft:
			// nothing further -- stays draft, published_at nil
		case StatusCanceled:
			// #0171: this test exercises "was published, later canceled"
			// (#0051's ruling -- stays visible), so route through published
			// first so published_at actually gets stamped, exactly as a real
			// admin canceling an announced workshop would. Canceling
			// straight from draft is a different case (published_at stays
			// nil, must NOT be visible) and has its own test below.
			if _, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, StartsAt: startsAt, Status: StatusPublished}); err != nil {
				t.Fatalf("transition %q to published (en route to canceled): %v", title, err)
			}
			if _, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, StartsAt: startsAt, Status: StatusCanceled}); err != nil {
				t.Fatalf("transition %q to canceled: %v", title, err)
			}
		default:
			if _, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, StartsAt: startsAt, Status: status}); err != nil {
				t.Fatalf("transition %q to %s: %v", title, status, err)
			}
		}
		return w
	}

	upcomingW := mk(uniqueTitle(t)+" upcoming", &future, StatusPublished)
	pastW := mk(uniqueTitle(t)+" past", &past, StatusPublished)
	draftW := mk(uniqueTitle(t)+" draft", &future, StatusDraft)
	tbdW := mk(uniqueTitle(t)+" tbd", nil, StatusPublished)
	canceledUpcomingW := mk(uniqueTitle(t)+" canceled upcoming", &future, StatusCanceled)
	canceledPastW := mk(uniqueTitle(t)+" canceled past", &past, StatusCanceled)

	gotUpcoming, gotPast, err := store.ListVisible(ctx, now)
	if err != nil {
		t.Fatalf("ListVisible: %v", err)
	}

	upcomingIDs := map[int64]bool{}
	for _, w := range gotUpcoming {
		upcomingIDs[w.ID] = true
		if w.Status != StatusPublished && w.Status != StatusCanceled {
			t.Errorf("upcoming contains draft workshop %d (status=%s)", w.ID, w.Status)
		}
	}
	if !upcomingIDs[upcomingW.ID] {
		t.Errorf("upcoming workshop %d missing from upcoming list", upcomingW.ID)
	}
	if !upcomingIDs[tbdW.ID] {
		t.Errorf("TBD (nil starts_at) published workshop %d missing from upcoming list", tbdW.ID)
	}
	if !upcomingIDs[canceledUpcomingW.ID] {
		t.Errorf("canceled-but-upcoming workshop %d missing from upcoming list", canceledUpcomingW.ID)
	}
	if upcomingIDs[pastW.ID] {
		t.Errorf("past workshop %d incorrectly in upcoming list", pastW.ID)
	}
	if upcomingIDs[draftW.ID] {
		t.Errorf("draft workshop %d leaked into upcoming list", draftW.ID)
	}

	pastIDs := map[int64]bool{}
	for _, w := range gotPast {
		pastIDs[w.ID] = true
		if w.Status != StatusPublished && w.Status != StatusCanceled {
			t.Errorf("past contains draft workshop %d (status=%s)", w.ID, w.Status)
		}
	}
	if !pastIDs[pastW.ID] {
		t.Errorf("past workshop %d missing from past list", pastW.ID)
	}
	if !pastIDs[canceledPastW.ID] {
		t.Errorf("canceled-and-past workshop %d missing from past list", canceledPastW.ID)
	}
	if pastIDs[upcomingW.ID] || pastIDs[tbdW.ID] || pastIDs[canceledUpcomingW.ID] {
		t.Errorf("upcoming/TBD workshop incorrectly in past list")
	}
	if pastIDs[draftW.ID] {
		t.Errorf("draft workshop %d leaked into past list", draftW.ID)
	}
}

// TestListVisible_ExcludesNeverPublishedCanceled is #0171's headline
// regression test: a workshop canceled directly from draft -- the never-
// published-but-canceled case every prior pass skipped, per #0135's review
// -- must NOT appear in ListVisible. draft -> canceled is a legal admin
// transition (issues/0171.md) and leaves published_at NULL (this package's
// "published_at's two transitions" doc comment: cancel only preserves
// whatever published_at already was), so status alone cannot be the guard.
func TestListVisible_ExcludesNeverPublishedCanceled(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	now := time.Now().UTC()
	future := now.Add(48 * time.Hour)

	w := createTestWorkshop(t, store, uniqueTitle(t)+" never-published-canceled")
	if w.PublishedAt != nil {
		t.Fatalf("freshly created workshop PublishedAt = %v, want nil", w.PublishedAt)
	}
	canceled, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, StartsAt: &future, Status: StatusCanceled})
	if err != nil {
		t.Fatalf("draft -> canceled: %v", err)
	}
	if canceled.PublishedAt != nil {
		t.Fatalf("PublishedAt = %v after draft -> canceled, want nil", canceled.PublishedAt)
	}

	upcoming, past, err := store.ListVisible(ctx, now)
	if err != nil {
		t.Fatalf("ListVisible: %v", err)
	}
	for _, got := range upcoming {
		if got.ID == w.ID {
			t.Errorf("never-published canceled workshop %d leaked into upcoming list", w.ID)
		}
	}
	for _, got := range past {
		if got.ID == w.ID {
			t.Errorf("never-published canceled workshop %d leaked into past list", w.ID)
		}
	}
}

// TestListVisible_ExcludesCanceledAfterUnpublish covers the third matrix
// cell #0171 asks for: published -> unpublished -> canceled. Unpublish
// clears published_at to NULL (TestUpdate_UnpublishClearsPublishedAt), and
// cancel then preserves whatever published_at already was -- so this
// workshop ends up in exactly the same state as one canceled straight from
// draft (Status=canceled, PublishedAt=nil), and the decision recorded in
// issues/0171.md's ## Fix is that it must be private: unpublishing is the
// admin's deliberate "take this back out of public view" action, and
// canceling afterward must not resurrect visibility.
func TestListVisible_ExcludesCanceledAfterUnpublish(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	now := time.Now().UTC()
	future := now.Add(48 * time.Hour)

	w := createTestWorkshop(t, store, uniqueTitle(t)+" unpublished-then-canceled")
	if _, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, StartsAt: &future, Status: StatusPublished}); err != nil {
		t.Fatalf("draft -> published: %v", err)
	}
	unpublished, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, StartsAt: &future, Status: StatusDraft})
	if err != nil {
		t.Fatalf("published -> draft (unpublish): %v", err)
	}
	if unpublished.PublishedAt != nil {
		t.Fatalf("PublishedAt = %v after unpublish, want nil", unpublished.PublishedAt)
	}
	canceled, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, StartsAt: &future, Status: StatusCanceled})
	if err != nil {
		t.Fatalf("draft -> canceled (after unpublish): %v", err)
	}
	if canceled.PublishedAt != nil {
		t.Fatalf("PublishedAt = %v after unpublish -> canceled, want nil (preserved from the unpublish step)", canceled.PublishedAt)
	}

	upcoming, past, err := store.ListVisible(ctx, now)
	if err != nil {
		t.Fatalf("ListVisible: %v", err)
	}
	for _, got := range upcoming {
		if got.ID == w.ID {
			t.Errorf("published->unpublished->canceled workshop %d leaked into upcoming list", w.ID)
		}
	}
	for _, got := range past {
		if got.ID == w.ID {
			t.Errorf("published->unpublished->canceled workshop %d leaked into past list", w.ID)
		}
	}
}

// TestDelete_BlockedByReferencingCampaign is #0051's binding carried-in
// acceptance criterion from #0050's review: DELETE must map SQLSTATE 23503
// on email_campaigns_workshop_id_fkey to a typed error the handler turns
// into 409, never a bare 500.
func TestDelete_BlockedByReferencingCampaign(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	w := createTestWorkshop(t, store, uniqueTitle(t))

	var campaignID int64
	unique := testdb.Unique()
	if err := pool.QueryRow(ctx,
		`INSERT INTO email_campaigns (name, subject, body_md, audience_mode, workshop_id, slug)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		fmt.Sprintf("zz-test-campaign-%d", unique), "Subject", "Body", "all", w.ID,
		fmt.Sprintf("zz-test-campaign-%d", unique),
	).Scan(&campaignID); err != nil {
		t.Fatalf("seed referencing campaign: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM email_campaigns WHERE id = $1`, campaignID)
	})

	err := store.Delete(ctx, w.ID)
	if !errors.Is(err, ErrHasCampaigns) {
		t.Fatalf("Delete blocked-by-campaign: err = %v, want ErrHasCampaigns", err)
	}

	// Confirm the row genuinely survives the refused delete.
	if _, gerr := store.GetByID(ctx, w.ID); gerr != nil {
		t.Fatalf("workshop %d missing after refused delete: %v", w.ID, gerr)
	}
}

func TestDelete_NotFound(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	err := store.Delete(context.Background(), 999999999)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete nonexistent id: err = %v, want ErrNotFound", err)
	}
}

func TestDelete_Succeeds(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	w := createTestWorkshop(t, store, uniqueTitle(t))
	if err := store.Delete(context.Background(), w.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.GetByID(context.Background(), w.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByID after delete: err = %v, want ErrNotFound", err)
	}
}

// ── Event types (#0613) ──────────────────────────────────────────────────────

// seedEventType adds a throwaway type. Register it before any listing using it,
// so cleanup removes the listing first.
func seedEventType(t *testing.T, pool *pgxpool.Pool, enabled bool) int64 {
	t.Helper()
	slug := fmt.Sprintf("zz-test-%d", testdb.Unique())
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO event_types (slug, name, enabled) VALUES ($1, $1, $2) RETURNING id`, slug, enabled).Scan(&id); err != nil {
		t.Fatalf("seed event type: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM event_types WHERE id = $1`, id) })
	return id
}

func setEventTypeEnabled(t *testing.T, pool *pgxpool.Pool, id int64, enabled bool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE event_types SET enabled = $2 WHERE id = $1`, id, enabled); err != nil {
		t.Fatal(err)
	}
}

func TestCreateDefaultsEventType(t *testing.T) {
	store := NewStore(testPool(t))
	w := createTestWorkshop(t, store, uniqueTitle(t))
	if w.EventTypeSlug != "workshop" || w.EventTypeName != "Workshop" || w.EventTypeID == 0 {
		t.Errorf("type = %d %q %q", w.EventTypeID, w.EventTypeSlug, w.EventTypeName)
	}
}

func TestCreateFollowsCurrentDefault(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	id := seedEventType(t, pool, true)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `UPDATE settings SET value = (SELECT id::text FROM event_types WHERE slug = 'workshop') WHERE key = 'default_event_type_id'`)
	})
	if _, err := pool.Exec(ctx, `UPDATE settings SET value = $1 WHERE key = 'default_event_type_id'`, strconv.FormatInt(id, 10)); err != nil {
		t.Fatal(err)
	}
	w := createTestWorkshop(t, store, uniqueTitle(t))
	if w.EventTypeID != id {
		t.Errorf("EventTypeID = %d, want %d", w.EventTypeID, id)
	}
}

func TestCreateNamesAMissingDefault(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `INSERT INTO settings (key, value, updated_at)
			SELECT 'default_event_type_id', id::text, now() FROM event_types WHERE slug = 'workshop'
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	})
	if _, err := pool.Exec(ctx, `DELETE FROM settings WHERE key = 'default_event_type_id'`); err != nil {
		t.Fatal(err)
	}
	_, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t)})
	if !errors.Is(err, ErrDefaultEventTypeUnset) || !strings.Contains(err.Error(), "default_event_type_id") {
		t.Errorf("err = %v, want ErrDefaultEventTypeUnset naming the key", err)
	}
	id := seedEventType(t, pool, true)
	w, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), EventTypeID: &id})
	if err != nil {
		t.Fatalf("explicit type: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM workshops WHERE id = $1`, w.ID) })
}

func TestCreateRefusesDisabledEventType(t *testing.T) {
	pool := testPool(t)
	id := seedEventType(t, pool, false)
	_, err := NewStore(pool).Create(context.Background(), CreateInput{Title: uniqueTitle(t), EventTypeID: &id})
	if !errors.Is(err, ErrEventTypeDisabled) {
		t.Errorf("err = %v", err)
	}
}

func TestCreateRefusesUnknownEventType(t *testing.T) {
	id := int64(-1)
	_, err := NewStore(testPool(t)).Create(context.Background(), CreateInput{Title: uniqueTitle(t), EventTypeID: &id})
	if !errors.Is(err, ErrEventTypeNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestUpdateKeepsDisabledEventType(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	id := seedEventType(t, pool, true)
	w, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), EventTypeID: &id})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM workshops WHERE id = $1`, w.ID) })
	setEventTypeEnabled(t, pool, id, false)
	got, err := store.Update(ctx, w.ID, UpdateInput{Title: "Kept", Status: StatusDraft, EventTypeID: &id})
	if err != nil {
		t.Fatal(err)
	}
	if got.EventTypeID != id || got.Title != "Kept" {
		t.Errorf("got = %+v", got)
	}
}

func TestUpdateRefusesMovingToDisabledEventType(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	id := seedEventType(t, pool, false)
	w := createTestWorkshop(t, store, uniqueTitle(t))
	_, err := store.Update(context.Background(), w.ID, UpdateInput{Title: w.Title, Status: StatusDraft, EventTypeID: &id})
	if !errors.Is(err, ErrEventTypeDisabled) {
		t.Errorf("err = %v", err)
	}
}

func TestUpdateNilEventTypeLeavesItUnchanged(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	id := seedEventType(t, pool, true)
	w, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), EventTypeID: &id})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM workshops WHERE id = $1`, w.ID) })
	got, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusDraft})
	if err != nil {
		t.Fatal(err)
	}
	if got.EventTypeID != id {
		t.Errorf("EventTypeID = %d, want %d", got.EventTypeID, id)
	}
}

func TestListVisibleKeepsDisabledTypeListings(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	id := seedEventType(t, pool, true)
	w, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), EventTypeID: &id})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM workshops WHERE id = $1`, w.ID) })
	if _, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusPublished}); err != nil {
		t.Fatal(err)
	}
	setEventTypeEnabled(t, pool, id, false)
	upcoming, _, err := store.ListVisible(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range upcoming {
		if u.ID == w.ID {
			return
		}
	}
	t.Errorf("listing %d missing from upcoming", w.ID)
}

// ── venues (#0617) ───────────────────────────────────────────────────────────

func venueStrp(s string) *string { return &s }

func seedVenue(t *testing.T, pool *pgxpool.Pool, enabled bool) venues.Venue {
	t.Helper()
	ctx := context.Background()
	store := venues.NewStore(pool)
	v, err := store.Create(ctx, venues.CreateInput{Name: fmt.Sprintf("Zz venue %d", testdb.Unique()), Address: venueStrp("1 Test St"), Note: venueStrp("Test note"), SortOrder: 900})
	if err != nil {
		t.Fatalf("seed venue: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `UPDATE workshops SET venue_id = NULL WHERE venue_id = $1`, v.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM venues WHERE id = $1`, v.ID)
	})
	if !enabled {
		setVenueEnabled(t, pool, v.ID, false)
		v.Enabled = false
	}
	return v
}

func setVenueEnabled(t *testing.T, pool *pgxpool.Pool, id int64, enabled bool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE venues SET enabled = $2 WHERE id = $1`, id, enabled); err != nil {
		t.Fatal(err)
	}
}

func seededDefaultVenue(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `SELECT id FROM venues WHERE name = 'Sequoia Fabrica' ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func restoreDefaultVenue(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `INSERT INTO settings (key, value, updated_at)
			SELECT 'default_venue_id', id::text, now() FROM venues WHERE name = 'Sequoia Fabrica'
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	})
}

func createWithVenue(t *testing.T, store *Store, venueID *int64) Workshop {
	t.Helper()
	w, err := store.Create(context.Background(), CreateInput{Title: uniqueTitle(t), VenueID: venueID})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() { _, _ = store.pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, w.ID) })
	return w
}

func TestCreateZeroValueHasNoVenue(t *testing.T) {
	store := NewStore(testPool(t))
	w := createWithVenue(t, store, nil)
	if w.VenueID != nil || w.LocationName != nil || w.LocationAddress != nil || w.LocationNote != nil {
		t.Errorf("venue=%v name=%v address=%v note=%v, want all nil", w.VenueID, w.LocationName, w.LocationAddress, w.LocationNote)
	}
}

func TestCreateWithDefaultVenue(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	w, err := store.Create(context.Background(), CreateInput{Title: uniqueTitle(t), DefaultVenue: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Delete(context.Background(), w.ID) })
	if w.VenueID == nil || *w.VenueID != seededDefaultVenue(t, pool) || w.LocationName == nil || *w.LocationName != "Sequoia Fabrica" {
		t.Errorf("venue=%v name=%v", w.VenueID, w.LocationName)
	}
}

func TestCreateDefaultVenueUnsetIsNamed(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	restoreDefaultVenue(t, pool)
	if _, err := pool.Exec(ctx, `DELETE FROM settings WHERE key = 'default_venue_id'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), DefaultVenue: true}); !errors.Is(err, ErrDefaultVenueUnset) {
		t.Errorf("missing setting err = %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('default_venue_id', '-1', now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), DefaultVenue: true}); !errors.Is(err, ErrDefaultVenueUnset) {
		t.Errorf("setting naming no row err = %v", err)
	}
	disabled := seedVenue(t, pool, false)
	if _, err := pool.Exec(ctx, `UPDATE settings SET value = $1 WHERE key = 'default_venue_id'`, strconv.FormatInt(disabled.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), DefaultVenue: true}); !errors.Is(err, ErrDefaultVenueUnset) {
		t.Errorf("setting naming a disabled row err = %v", err)
	}
}

func TestCreateRefusesDisabledVenue(t *testing.T) {
	pool := testPool(t)
	v := seedVenue(t, pool, false)
	if _, err := NewStore(pool).Create(context.Background(), CreateInput{Title: uniqueTitle(t), VenueID: &v.ID}); !errors.Is(err, ErrVenueDisabled) {
		t.Errorf("err = %v, want ErrVenueDisabled", err)
	}
}

func TestCreateRefusesUnknownVenue(t *testing.T) {
	missing := int64(-1)
	if _, err := NewStore(testPool(t)).Create(context.Background(), CreateInput{Title: uniqueTitle(t), VenueID: &missing}); !errors.Is(err, ErrVenueNotFound) {
		t.Errorf("err = %v, want ErrVenueNotFound", err)
	}
}

func TestUpdateKeepsADisabledVenue(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	v := seedVenue(t, pool, true)
	w := createWithVenue(t, store, &v.ID)
	setVenueEnabled(t, pool, v.ID, false)
	got, err := store.Update(context.Background(), w.ID, UpdateInput{Title: "Kept", Status: StatusDraft, VenueID: &v.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.VenueID == nil || *got.VenueID != v.ID || got.Title != "Kept" {
		t.Errorf("updated = %+v", got)
	}
}

func TestUpdateRefusesMovingToADisabledVenue(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	v := seedVenue(t, pool, false)
	w := createWithVenue(t, store, nil)
	if _, err := store.Update(context.Background(), w.ID, UpdateInput{Title: w.Title, Status: StatusDraft, VenueID: &v.ID}); !errors.Is(err, ErrVenueDisabled) {
		t.Errorf("err = %v, want ErrVenueDisabled", err)
	}
	missing := int64(-1)
	if _, err := store.Update(context.Background(), w.ID, UpdateInput{Title: w.Title, Status: StatusDraft, VenueID: &missing}); !errors.Is(err, ErrVenueNotFound) {
		t.Errorf("err = %v, want ErrVenueNotFound", err)
	}
}

func TestUpdateClearsVenue(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	v := seedVenue(t, pool, true)
	w := createWithVenue(t, store, &v.ID)
	got, err := store.Update(context.Background(), w.ID, UpdateInput{Title: w.Title, Status: StatusDraft})
	if err != nil {
		t.Fatal(err)
	}
	if got.VenueID != nil || got.LocationName != nil {
		t.Errorf("venue=%v name=%v, want nil", got.VenueID, got.LocationName)
	}
}

func TestReadsLocationFromVenue(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	v := seedVenue(t, pool, true)
	w := createWithVenue(t, store, &v.ID)
	got, err := store.GetByID(context.Background(), w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LocationName == nil || *got.LocationName != v.Name || *got.LocationAddress != "1 Test St" || *got.LocationNote != "Test note" {
		t.Errorf("name=%v address=%v note=%v", got.LocationName, got.LocationAddress, got.LocationNote)
	}
}

// TestWorkshopReadsIgnoreRetiredLocationColumns proves one source of truth while
// the three retired text columns still exist: reads come from the venue, and a
// write leaves the text as it found it. The follow-up that drops them deletes
// this test.
func TestWorkshopReadsIgnoreRetiredLocationColumns(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	v := seedVenue(t, pool, true)
	w := createWithVenue(t, store, &v.ID)
	if _, err := pool.Exec(ctx, `UPDATE workshops SET location_name = 'SENTINEL', location_address = 'SENTINEL', location_note = 'SENTINEL' WHERE id = $1`, w.ID); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetByID(ctx, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if *got.LocationName != v.Name || *got.LocationAddress != "1 Test St" || *got.LocationNote != "Test note" {
		t.Errorf("read name=%v address=%v note=%v", *got.LocationName, *got.LocationAddress, *got.LocationNote)
	}
	if _, err := store.Update(ctx, w.ID, UpdateInput{Title: "Edited", Status: StatusDraft}); err != nil {
		t.Fatal(err)
	}
	var name, address, note string
	if err := pool.QueryRow(ctx, `SELECT location_name, location_address, location_note FROM workshops WHERE id = $1`, w.ID).Scan(&name, &address, &note); err != nil {
		t.Fatal(err)
	}
	if name != "SENTINEL" || address != "SENTINEL" || note != "SENTINEL" {
		t.Errorf("text after update = %q %q %q, want the sentinel", name, address, note)
	}
}

// TestCreateDefaultVenueRacingDisable moves the default away from x and disables
// x while a listing is created on the default. Create holds the setting's lock
// from reading it until it commits, so it must never see a disabled default.
func TestCreateDefaultVenueRacingDisable(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	venueStore := venues.NewStore(pool)
	ctx := context.Background()
	restoreDefaultVenue(t, pool)
	fallback := seededDefaultVenue(t, pool)
	x := seedVenue(t, pool, true)
	in := venues.UpdateInput{Name: x.Name, Address: x.Address, Note: x.Note, SortOrder: x.SortOrder}
	for round := 0; round < 20; round++ {
		setVenueEnabled(t, pool, x.ID, true)
		if err := venueStore.SetDefault(ctx, x.ID); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		created := make(chan error, 1)
		var w Workshop
		go func() {
			<-start
			var err error
			w, err = store.Create(ctx, CreateInput{Title: uniqueTitle(t), DefaultVenue: true})
			created <- err
		}()
		moved := make(chan error, 1)
		go func() {
			<-start
			if err := venueStore.SetDefault(ctx, fallback); err != nil {
				moved <- err
				return
			}
			_, err := venueStore.Update(ctx, x.ID, in)
			moved <- err
		}()
		close(start)
		if err := <-created; err != nil {
			t.Errorf("round %d: Create: %v", round, err)
		} else {
			id := w.ID
			t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, id) })
		}
		if err := <-moved; err != nil {
			t.Errorf("round %d: move and disable: %v", round, err)
		}
	}
}

// TestCreateRejectsEndsBeforeStart pins ErrEndsBeforeStart on Create
// (#0677): an end before or equal to the start is refused with no row
// written, and a start with no end is fine.
func TestCreateRejectsEndsBeforeStart(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	start := time.Date(2030, 3, 4, 18, 0, 0, 0, time.UTC)
	for name, end := range map[string]time.Time{"before": start.Add(-time.Hour), "equal": start} {
		title := uniqueTitle(t)
		_, err := store.Create(ctx, CreateInput{Title: title, StartsAt: &start, EndsAt: &end})
		if !errors.Is(err, ErrEndsBeforeStart) {
			t.Errorf("%s: err = %v, want ErrEndsBeforeStart", name, err)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM workshops WHERE title = $1`, title).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d rows written (err %v)", name, n, err)
		}
	}
	w, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), StartsAt: &start})
	if err != nil {
		t.Fatalf("start without end: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, w.ID) })
}

// TestUpdateRejectsEndsBeforeStart is Update's half of the same rule.
func TestUpdateRejectsEndsBeforeStart(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	w := createTestWorkshop(t, store, uniqueTitle(t))
	start := time.Date(2030, 3, 4, 18, 0, 0, 0, time.UTC)
	for name, end := range map[string]time.Time{"before": start.Add(-time.Minute), "equal": start} {
		_, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusDraft, StartsAt: &start, EndsAt: &end})
		if !errors.Is(err, ErrEndsBeforeStart) {
			t.Errorf("%s: err = %v, want ErrEndsBeforeStart", name, err)
		}
	}
	end := start.Add(2 * time.Hour)
	if _, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusDraft, StartsAt: &start, EndsAt: &end}); err != nil {
		t.Errorf("valid times: %v", err)
	}
	if _, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusDraft, StartsAt: &start}); err != nil {
		t.Errorf("start without end: %v", err)
	}
}

// TestStore_CoverAltRoundTrip is #0572: cover_alt is written by Create, read
// back by Get, and cleared by an Update that carries nil (UpdateInput is
// fully resolved).
func TestStore_CoverAltRoundTrip(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	alt := "A soldering iron resting on a breadboard"

	w, err := store.Create(ctx, CreateInput{Title: uniqueTitle(t), CoverAlt: &alt})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workshops WHERE id = $1`, w.ID) })
	if w.CoverAlt == nil || *w.CoverAlt != alt {
		t.Fatalf("Create returned CoverAlt %v, want %q", w.CoverAlt, alt)
	}
	got, err := store.GetByID(ctx, w.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.CoverAlt == nil || *got.CoverAlt != alt {
		t.Fatalf("Get CoverAlt = %v, want %q", got.CoverAlt, alt)
	}
	updated, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: StatusDraft})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.CoverAlt != nil {
		t.Fatalf("Update with nil CoverAlt left %q, want cleared", *updated.CoverAlt)
	}
}

// TestUpdateLumaPinURL covers #0650's pinned Luma link: Update stores it,
// nil clears it, and the column's CHECK refuses a non-canonical link.
func TestUpdateLumaPinURL(t *testing.T) {
	pool := testPool(t)
	store := NewStore(pool)
	ctx := context.Background()
	w := createTestWorkshop(t, store, uniqueTitle(t))
	pin := "https://luma.com/abc123"
	if _, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: w.Status, LumaPinURL: &pin}); err != nil {
		t.Fatalf("Update with pin: %v", err)
	}
	got, err := store.GetByID(ctx, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LumaPinURL == nil || *got.LumaPinURL != pin {
		t.Fatalf("LumaPinURL = %v, want %q", got.LumaPinURL, pin)
	}
	if _, err := store.Update(ctx, w.ID, UpdateInput{Title: w.Title, Status: w.Status}); err != nil {
		t.Fatalf("Update clearing pin: %v", err)
	}
	if got, _ = store.GetByID(ctx, w.ID); got.LumaPinURL != nil {
		t.Fatalf("LumaPinURL = %q after clearing, want nil", *got.LumaPinURL)
	}
	_, err = pool.Exec(ctx, `UPDATE workshops SET luma_pin_url = 'https://lu.ma/x' WHERE id = $1`, w.ID)
	if err == nil || !strings.Contains(err.Error(), "23514") {
		t.Fatalf("raw non-canonical pin: err = %v, want a check violation", err)
	}
}
