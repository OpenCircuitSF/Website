package subscribers

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// SubscriberSources is subscribers_source_check's value set (000023), in
// that order; growth reports a count for each.
var SubscriberSources = []string{SubscriberSourceSignupForm, SubscriberSourceImport, SubscriberSourceAdminManual, SubscriberSourceAPI}

// GrowthBucket is one time bucket of GrowthBuckets' result (#0741): counts
// only, never a per-subscriber row.
type GrowthBucket struct {
	Confirmed, Imported, Unsubscribed, Bounced, Complained, ActiveAtEnd int64
	// NewBySource splits Confirmed+Imported by subscribers.source; every
	// SubscriberSources key is present.
	NewBySource map[string]int64
}

// GrowthBuckets returns len(edges)-1 buckets, [edges[i], edges[i+1]), of
// list growth rebuilt from the current subscriber rows (#0741). The
// predicates are Growth30Days' (whose doc comment carries their history):
// a row joined at confirmed_at when set (kind confirmed), otherwise at
// created_at when it is an import with a recorded prior consent (kind
// imported); any other row never joined and is ignored. A joined row left
// at unsubscribed_at when set; otherwise, when its status is bounced or
// complained, at its latest bounce or complaint event (updated_at when it
// has none), never earlier than it joined. ActiveAtEnd counts rows joined
// before the bucket's end and not left by then. Synthetic rows are
// excluded throughout. An erased subscriber is gone from every bucket, and
// a restarted signup counts only its latest cycle, as on the dashboard.
func (s *Store) GrowthBuckets(ctx context.Context, edges []time.Time) ([]GrowthBucket, error) {
	if len(edges) < 2 {
		return nil, errors.New("subscribers: growth needs at least two edges")
	}
	utc := make([]time.Time, len(edges))
	for i, e := range edges {
		if i > 0 && !e.After(edges[i-1]) {
			return nil, errors.New("subscribers: growth edges must be strictly increasing")
		}
		utc[i] = e.UTC()
	}
	out := make([]GrowthBucket, len(edges)-1)
	for i := range out {
		out[i].NewBySource = make(map[string]int64, len(SubscriberSources))
		for _, src := range SubscriberSources {
			out[i].NewBySource[src] = 0
		}
	}
	rows, err := s.pool.Query(ctx, `
WITH e AS (
  SELECT ord::int AS i, t AS start, lead(t) OVER (ORDER BY ord) AS stop
    FROM unnest($1::timestamptz[]) WITH ORDINALITY AS u(t, ord)
), b AS (
  SELECT i, start, stop FROM e WHERE stop IS NOT NULL
), raw AS (
  SELECT s.source,
         CASE WHEN s.confirmed_at IS NOT NULL THEN 'confirmed' ELSE 'imported' END AS join_kind,
         COALESCE(s.confirmed_at,
                  CASE WHEN s.source = $2 AND s.consent_basis = ANY($3::text[]) THEN s.created_at END) AS joined_at,
         CASE WHEN s.unsubscribed_at IS NOT NULL THEN s.unsubscribed_at
              WHEN s.status = ANY($4::text[]) THEN COALESCE(
                   (SELECT max(ev.created_at) FROM subscriber_events ev
                     WHERE ev.subscriber_id = s.id AND ev.action = ANY($5::text[])),
                   s.updated_at)
         END AS left_at,
         CASE WHEN s.unsubscribed_at IS NOT NULL THEN 'unsubscribed' ELSE s.status END AS left_kind
    FROM subscribers s
   WHERE s.synthetic = false
), f AS (
  SELECT source, join_kind, joined_at, left_kind,
         CASE WHEN left_at IS NULL THEN NULL ELSE GREATEST(left_at, joined_at) END AS left_at
    FROM raw WHERE joined_at IS NOT NULL
)
SELECT b.i, f.source,
  count(f.joined_at) FILTER (WHERE f.join_kind = 'confirmed' AND f.joined_at >= b.start AND f.joined_at < b.stop),
  count(f.joined_at) FILTER (WHERE f.join_kind = 'imported'  AND f.joined_at >= b.start AND f.joined_at < b.stop),
  count(f.joined_at) FILTER (WHERE f.left_kind = 'unsubscribed' AND f.left_at >= b.start AND f.left_at < b.stop),
  count(f.joined_at) FILTER (WHERE f.left_kind = $6 AND f.left_at >= b.start AND f.left_at < b.stop),
  count(f.joined_at) FILTER (WHERE f.left_kind = $7 AND f.left_at >= b.start AND f.left_at < b.stop),
  count(f.joined_at) FILTER (WHERE f.joined_at < b.stop AND (f.left_at IS NULL OR f.left_at >= b.stop))
  FROM b LEFT JOIN f ON true
 GROUP BY b.i, f.source
 ORDER BY b.i`,
		utc, SubscriberSourceImport, growthArrivalConsentBases,
		[]string{StatusBounced, StatusComplained},
		[]string{string(ActionBouncedHard), string(ActionBouncedSoft), string(ActionComplained)},
		StatusBounced, StatusComplained)
	if err != nil {
		return nil, fmt.Errorf("subscribers: computing growth buckets: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var i int
		var source *string
		var confirmed, imported, unsub, bounced, complained, active int64
		if err := rows.Scan(&i, &source, &confirmed, &imported, &unsub, &bounced, &complained, &active); err != nil {
			return nil, fmt.Errorf("subscribers: scanning growth bucket: %w", err)
		}
		if i < 1 || i > len(out) {
			return nil, fmt.Errorf("subscribers: growth bucket index %d out of range", i)
		}
		b := &out[i-1]
		b.Confirmed += confirmed
		b.Imported += imported
		b.Unsubscribed += unsub
		b.Bounced += bounced
		b.Complained += complained
		b.ActiveAtEnd += active
		if source != nil {
			b.NewBySource[*source] += confirmed + imported
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("subscribers: iterating growth buckets: %w", err)
	}
	return out, nil
}
