package subscribers

import (
	"context"
	"testing"
	"time"
)

// growthArrivalOffset puts the fixture's arrivals 45 days back, outside
// every other test's recent window (TestGrowth30Days_* assume nothing else
// confirmed in the last few hours); departures stay near now, since bounce
// and complaint events land at the real clock.
const growthArrivalOffset = 45 * 24 * time.Hour

// growthFixture seeds #0741's arrivals and departures and returns nothing:
// callers compare before/after deltas only, since the shared table is never
// empty. With base = t0 - growthArrivalOffset:
//
//	bucket 0 [base-3h, base-2h): A, C, D confirmed
//	bucket 1 [base-2h, base-1h): B confirmed; a prior-consent import
//	bucket 2 [base-1h, t0+1h):   B unsubscribed; C bounced; D complained
func growthFixture(t *testing.T, store *Store, t0 time.Time) {
	t.Helper()
	base := t0.Add(-growthArrivalOffset)
	ctx := context.Background()
	pool := store.pool
	confirmed := func(at time.Time) Subscriber {
		t.Helper()
		s, err := store.Create(ctx, NewSignup{Email: uniqueEmail(t), ConfirmTTL: 24 * time.Hour}, base.Add(-4*time.Hour))
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if _, err := store.Confirm(ctx, *s.ConfirmToken, at); err != nil {
			t.Fatalf("Confirm: %v", err)
		}
		return s
	}
	confirmed(base.Add(-150 * time.Minute))
	b := confirmed(base.Add(-100 * time.Minute))
	if _, err := store.Unsubscribe(ctx, b.ID, SourceOneClick, t0.Add(-30*time.Minute)); err != nil {
		t.Fatalf("Unsubscribe: %v", err)
	}
	if _, err := NewImportStore(pool).Commit(ctx, validCommitInput(t, []ImportRow{{Email: uniqueEmail(t)}}), base.Add(-90*time.Minute)); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	c := confirmed(base.Add(-170 * time.Minute))
	if _, err := store.MarkBounced(ctx, c.ID, t0); err != nil {
		t.Fatalf("MarkBounced: %v", err)
	}
	if err := RecordEventTx(ctx, pool, Event{SubscriberID: &c.ID, Email: c.Email, Action: ActionBouncedHard}); err != nil {
		t.Fatalf("RecordEventTx bounce: %v", err)
	}
	d := confirmed(base.Add(-160 * time.Minute))
	if _, err := store.MarkComplained(ctx, d.ID, t0); err != nil {
		t.Fatalf("MarkComplained: %v", err)
	}
	if err := RecordEventTx(ctx, pool, Event{SubscriberID: &d.ID, Email: d.Email, Action: ActionComplained}); err != nil {
		t.Fatalf("RecordEventTx complaint: %v", err)
	}
}

func mustGrowth(t *testing.T, store *Store, edges []time.Time) []GrowthBucket {
	t.Helper()
	g, err := store.GrowthBuckets(context.Background(), edges)
	if err != nil {
		t.Fatalf("GrowthBuckets: %v", err)
	}
	if len(g) != len(edges)-1 {
		t.Fatalf("GrowthBuckets returned %d buckets, want %d", len(g), len(edges)-1)
	}
	return g
}

type growthDelta struct{ confirmed, imported, unsub, bounced, complained, active int64 }

func deltaOf(before, after GrowthBucket) growthDelta {
	return growthDelta{
		after.Confirmed - before.Confirmed, after.Imported - before.Imported, after.Unsubscribed - before.Unsubscribed,
		after.Bounced - before.Bounced, after.Complained - before.Complained, after.ActiveAtEnd - before.ActiveAtEnd,
	}
}

func TestGrowthBuckets_CountsArrivalsAndDepartures(t *testing.T) {
	store := NewStore(testPool(t))
	t0 := time.Now()
	base := t0.Add(-growthArrivalOffset)
	edges := []time.Time{base.Add(-3 * time.Hour), base.Add(-2 * time.Hour), base.Add(-time.Hour), t0.Add(time.Hour)}
	before := mustGrowth(t, store, edges)
	growthFixture(t, store, t0)
	after := mustGrowth(t, store, edges)

	want := []growthDelta{
		{confirmed: 3, active: 3},
		{confirmed: 1, imported: 1, active: 5},
		{unsub: 1, bounced: 1, complained: 1, active: 2},
	}
	for i := range want {
		got := deltaOf(before[i], after[i])
		if got != want[i] {
			t.Errorf("bucket %d delta = %+v, want %+v", i, got, want[i])
		}
	}
	// active_at_end moves by net from one bucket to the next.
	for i := 1; i < len(after); i++ {
		a := after[i]
		net := a.Confirmed + a.Imported - a.Unsubscribed - a.Bounced - a.Complained
		if a.ActiveAtEnd-after[i-1].ActiveAtEnd != net {
			t.Errorf("bucket %d: active_at_end moved %d, net %d", i, a.ActiveAtEnd-after[i-1].ActiveAtEnd, net)
		}
	}
	if d := after[1].NewBySource[SubscriberSourceImport] - before[1].NewBySource[SubscriberSourceImport]; d != 1 {
		t.Errorf("bucket 1 new_by_source.import delta = %d, want 1", d)
	}
	for i := range after {
		var sum, sumBefore int64
		for _, src := range SubscriberSources {
			sum += after[i].NewBySource[src]
			sumBefore += before[i].NewBySource[src]
		}
		if sum != after[i].Confirmed+after[i].Imported || sumBefore != before[i].Confirmed+before[i].Imported {
			t.Errorf("bucket %d: new_by_source sums to %d, want %d", i, sum, after[i].Confirmed+after[i].Imported)
		}
	}
}

func TestGrowthBuckets_ExcludesSyntheticAndUnconfirmed(t *testing.T) {
	store := NewStore(testPool(t))
	ctx := context.Background()
	t0 := time.Now()
	edges := []time.Time{t0.Add(-3 * time.Hour), t0.Add(-time.Hour), t0.Add(time.Hour)}
	before := mustGrowth(t, store, edges)

	syn, err := store.Create(ctx, NewSignup{Email: uniqueEmail(t), ConfirmTTL: 24 * time.Hour, Synthetic: true}, t0.Add(-2*time.Hour))
	if err != nil {
		t.Fatalf("Create synthetic: %v", err)
	}
	if _, err := store.Confirm(ctx, *syn.ConfirmToken, t0.Add(-90*time.Minute)); err != nil {
		t.Fatalf("Confirm synthetic: %v", err)
	}
	if _, err := store.Create(ctx, NewSignup{Email: uniqueEmail(t), ConfirmTTL: 24 * time.Hour}, t0.Add(-2*time.Hour)); err != nil {
		t.Fatalf("Create pending: %v", err)
	}
	pb, err := store.Create(ctx, NewSignup{Email: uniqueEmail(t), ConfirmTTL: 24 * time.Hour}, t0.Add(-2*time.Hour))
	if err != nil {
		t.Fatalf("Create pending-bounced: %v", err)
	}
	if _, err := store.MarkBounced(ctx, pb.ID, t0); err != nil {
		t.Fatalf("MarkBounced: %v", err)
	}

	after := mustGrowth(t, store, edges)
	for i := range after {
		if got := deltaOf(before[i], after[i]); got != (growthDelta{}) {
			t.Errorf("bucket %d delta = %+v, want none", i, got)
		}
	}
}

func TestGrowthBuckets_MatchesGrowth30Days(t *testing.T) {
	store := NewStore(testPool(t))
	ctx := context.Background()
	t0 := time.Now()
	since := t0.Add(-growthArrivalOffset - 3*time.Hour)
	edges := []time.Time{since, t0.Add(24 * time.Hour)}
	c0, i0, u0, err := store.Growth30Days(ctx, since)
	if err != nil {
		t.Fatalf("Growth30Days: %v", err)
	}
	before := mustGrowth(t, store, edges)
	growthFixture(t, store, t0)
	c1, i1, u1, err := store.Growth30Days(ctx, since)
	if err != nil {
		t.Fatalf("Growth30Days: %v", err)
	}
	d := deltaOf(before[0], mustGrowth(t, store, edges)[0])
	if d.confirmed != c1-c0 || d.imported != i1-i0 || d.unsub != u1-u0 {
		t.Errorf("growth delta %+v; Growth30Days delta confirmed %d imported %d unsubscribed %d", d, c1-c0, i1-i0, u1-u0)
	}
}

func TestGrowthBuckets_ActiveAtEndTracksStatusCounts(t *testing.T) {
	store := NewStore(testPool(t))
	ctx := context.Background()
	t0 := time.Now()
	edges := []time.Time{t0.Add(-growthArrivalOffset - 3*time.Hour), t0.Add(24 * time.Hour)}
	s0, err := store.StatusCounts(ctx)
	if err != nil {
		t.Fatalf("StatusCounts: %v", err)
	}
	before := mustGrowth(t, store, edges)
	growthFixture(t, store, t0)
	s1, err := store.StatusCounts(ctx)
	if err != nil {
		t.Fatalf("StatusCounts: %v", err)
	}
	after := mustGrowth(t, store, edges)
	if got, want := after[0].ActiveAtEnd-before[0].ActiveAtEnd, s1[StatusActive]-s0[StatusActive]; got != want {
		t.Errorf("active_at_end delta = %d, StatusCounts active delta = %d", got, want)
	}
}

func TestGrowthBuckets_EmptyBucketsPresent(t *testing.T) {
	store := NewStore(testPool(t))
	var edges []time.Time
	for d := 0; d <= 4; d++ {
		edges = append(edges, time.Date(2001, 3, 1+d, 0, 0, 0, 0, time.UTC))
	}
	g := mustGrowth(t, store, edges)
	for i, b := range g {
		if b.Confirmed != 0 || b.Imported != 0 || b.Unsubscribed != 0 || b.Bounced != 0 || b.Complained != 0 || b.ActiveAtEnd < 0 {
			t.Errorf("bucket %d = %+v, want zero counts", i, b)
		}
		for _, src := range SubscriberSources {
			if n, ok := b.NewBySource[src]; !ok || n != 0 {
				t.Errorf("bucket %d new_by_source[%s] = %d (present %v), want 0", i, src, n, ok)
			}
		}
	}
}

func TestGrowthBuckets_RejectsBadEdges(t *testing.T) {
	store := NewStore(testPool(t))
	t0 := time.Now()
	for name, edges := range map[string][]time.Time{
		"one":        {t0},
		"equal":      {t0, t0},
		"decreasing": {t0, t0.Add(-time.Hour)},
	} {
		if _, err := store.GrowthBuckets(context.Background(), edges); err == nil {
			t.Errorf("%s: GrowthBuckets accepted %v", name, edges)
		}
	}
}
