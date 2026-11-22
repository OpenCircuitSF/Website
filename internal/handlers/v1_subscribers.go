package handlers

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/apitokens"
	"github.com/brennanMKE/OpenCircuitSF/internal/subscribers"
)

// subscriberStatsStore is what #0741's mailing-list counts read; every
// method returns aggregates, never a per-subscriber row.
type subscriberStatsStore interface {
	StatusCounts(ctx context.Context) (map[string]int64, error)
	Growth30Days(ctx context.Context, since time.Time) (confirmed, imported, unsubscribed int64, err error)
	ActiveInterestCounts(ctx context.Context) ([]subscribers.InterestCount, error)
	GrowthBuckets(ctx context.Context, edges []time.Time) ([]subscribers.GrowthBucket, error)
}

var _ subscriberStatsStore = (*subscribers.Store)(nil)

// maxGrowthBuckets caps get_subscriber_growth's range.
const maxGrowthBuckets = 366

// subscriberOp runs get_subscriber_summary and get_subscriber_growth
// (#0741). now is a field so tests can pin the clock.
type subscriberOp struct {
	subs      subscriberStatsStore
	interests interestLister
	now       func() time.Time
}

type subscriberLast30 struct {
	Since        string `json:"since"`
	Confirmed    int64  `json:"confirmed"`
	Imported     int64  `json:"imported"`
	Unsubscribed int64  `json:"unsubscribed"`
	Net          int64  `json:"net"`
}

type subscriberInterestCount struct {
	Slug              string `json:"slug"`
	Name              string `json:"name"`
	ActiveSubscribers int64  `json:"active_subscribers"`
}

type subscriberSummaryView struct {
	AsOf         string                    `json:"as_of"`
	Active       int64                     `json:"active"`
	Pending      int64                     `json:"pending"`
	Unsubscribed int64                     `json:"unsubscribed"`
	Bounced      int64                     `json:"bounced"`
	Complained   int64                     `json:"complained"`
	Last30Days   subscriberLast30          `json:"last_30_days"`
	Interests    []subscriberInterestCount `json:"interests"`
	Summary      string                    `json:"summary"`
}

type subscriberGrowthIn struct {
	Since  *string `json:"since,omitempty" query:"since" jsonschema:"range start, RFC 3339; floored to the start of its Pacific bucket (default 30 days, 12 weeks or 12 months before until)"`
	Until  *string `json:"until,omitempty" query:"until" jsonschema:"range end, RFC 3339 (default now); rounded up to the next Pacific bucket boundary"`
	Bucket *string `json:"bucket,omitempty" query:"bucket" jsonschema:"day, week (Monday start) or month (default day); at most 366 buckets"`
}

type subscriberGrowthCounts struct {
	Confirmed    int64            `json:"confirmed"`
	Imported     int64            `json:"imported"`
	New          int64            `json:"new"`
	Unsubscribed int64            `json:"unsubscribed"`
	Bounced      int64            `json:"bounced"`
	Complained   int64            `json:"complained"`
	Lost         int64            `json:"lost"`
	Net          int64            `json:"net"`
	NewBySource  map[string]int64 `json:"new_by_source"`
}

type subscriberGrowthBucket struct {
	Start        string           `json:"start"`
	End          string           `json:"end"`
	Complete     bool             `json:"complete"`
	Confirmed    int64            `json:"confirmed"`
	Imported     int64            `json:"imported"`
	New          int64            `json:"new"`
	Unsubscribed int64            `json:"unsubscribed"`
	Bounced      int64            `json:"bounced"`
	Complained   int64            `json:"complained"`
	Lost         int64            `json:"lost"`
	Net          int64            `json:"net"`
	ActiveAtEnd  int64            `json:"active_at_end"`
	NewBySource  map[string]int64 `json:"new_by_source"`
}

type subscriberGrowthView struct {
	Bucket        string                   `json:"bucket"`
	TimeZone      string                   `json:"time_zone"`
	Since         string                   `json:"since"`
	Until         string                   `json:"until"`
	ActiveAtStart int64                    `json:"active_at_start"`
	ActiveAtEnd   int64                    `json:"active_at_end"`
	Buckets       []subscriberGrowthBucket `json:"buckets"`
	Total         subscriberGrowthCounts   `json:"total"`
	Summary       string                   `json:"summary"`
}

func subscriberOperations(d V1Deps) []api.Operation {
	op := &subscriberOp{subs: d.Subscribers, interests: d.Interests, now: time.Now}
	return []api.Operation{
		api.Define(api.Operation{
			Name: "get_subscriber_summary", Method: http.MethodGet, Path: "/api/v1/subscribers/summary",
			Scope:   apitokens.ScopeEngagementRead,
			Summary: "How many people are on the mailing list now: active, pending, unsubscribed, bounced and complained, the last 30 days' growth, and active subscribers per topic.",
			Description: "Counts only, never an address or any per-person row. Counts match the admin overview: synthetic test recipients are excluded, " +
				"and last_30_days uses the overview's definitions. For a time series use get_subscriber_growth. Times have a Pacific offset.",
		}, func(ctx context.Context, _ struct{}) (subscriberSummaryView, error) { return op.summary(ctx) }),
		api.Define(api.Operation{
			Name: "get_subscriber_growth", Method: http.MethodGet, Path: "/api/v1/subscribers/growth",
			Scope:   apitokens.ScopeEngagementRead,
			Summary: "New subscribers, unsubscribes, bounces and complaints per Pacific day, week or month, with the active total at the end of each, so list growth can be charted.",
			Description: "Counts only, never an address or any per-person row. Growth is a confirmed double opt-in (or an import with recorded prior consent); " +
				"an unconfirmed signup is not growth. Losses are timed by the unsubscribe, bounce or complaint. Every bucket is present, with zeros when " +
				"nothing happened; new_by_source splits arrivals by signup_form, import, admin_manual and api. Synthetic test recipients are excluded. " +
				"Times have a Pacific offset.",
		}, op.growth),
	}
}

func (op *subscriberOp) summary(ctx context.Context) (subscriberSummaryView, error) {
	now := op.now()
	counts, err := op.subs.StatusCounts(ctx)
	if err != nil {
		return subscriberSummaryView{}, err
	}
	since := now.Add(-30 * 24 * time.Hour)
	c, im, un, err := op.subs.Growth30Days(ctx, since)
	if err != nil {
		return subscriberSummaryView{}, err
	}
	ic, err := op.subs.ActiveInterestCounts(ctx)
	if err != nil {
		return subscriberSummaryView{}, err
	}
	bySlug := map[string]int64{}
	for _, x := range ic {
		bySlug[x.Slug] = x.Count
	}
	type ranked struct {
		v     subscriberInterestCount
		order int
	}
	var rs []ranked
	if op.interests != nil {
		all, err := op.interests.ListAll(ctx)
		if err != nil {
			return subscriberSummaryView{}, err
		}
		for _, i := range all {
			if !i.Active {
				continue
			}
			rs = append(rs, ranked{subscriberInterestCount{Slug: i.Slug, Name: i.Name, ActiveSubscribers: bySlug[i.Slug]}, i.SortOrder})
		}
	}
	sort.SliceStable(rs, func(a, b int) bool {
		if rs[a].v.ActiveSubscribers != rs[b].v.ActiveSubscribers {
			return rs[a].v.ActiveSubscribers > rs[b].v.ActiveSubscribers
		}
		return rs[a].order < rs[b].order
	})
	v := subscriberSummaryView{
		AsOf:   now.In(announceLocation).Format(time.RFC3339),
		Active: counts[subscribers.StatusActive], Pending: counts[subscribers.StatusPending],
		Unsubscribed: counts[subscribers.StatusUnsubscribed], Bounced: counts[subscribers.StatusBounced],
		Complained: counts[subscribers.StatusComplained],
		Last30Days: subscriberLast30{
			Since: since.In(announceLocation).Format(time.RFC3339), Confirmed: c, Imported: im, Unsubscribed: un, Net: c + im - un,
		},
		Interests: make([]subscriberInterestCount, 0, len(rs)),
	}
	for _, r := range rs {
		v.Interests = append(v.Interests, r.v)
	}
	v.Summary = fmt.Sprintf("%d active subscribers, %d pending. Last 30 days: %d confirmed, %d imported, %d unsubscribed, net %+d.",
		v.Active, v.Pending, c, im, un, v.Last30Days.Net)
	return v, nil
}

// growthFloor is the start of t's Pacific bucket.
func growthFloor(t time.Time, bucket string) time.Time {
	t = t.In(announceLocation)
	y, m, d := t.Date()
	switch bucket {
	case "week":
		back := (int(t.Weekday()) + 6) % 7 // Monday = 0
		return time.Date(y, m, d-back, 0, 0, 0, 0, announceLocation)
	case "month":
		return time.Date(y, m, 1, 0, 0, 0, 0, announceLocation)
	}
	return time.Date(y, m, d, 0, 0, 0, 0, announceLocation)
}

// growthNext is the bucket boundary after start (a bucket start).
func growthNext(start time.Time, bucket string) time.Time {
	y, m, d := start.Date()
	switch bucket {
	case "week":
		return time.Date(y, m, d+7, 0, 0, 0, 0, announceLocation)
	case "month":
		return time.Date(y, m+1, 1, 0, 0, 0, 0, announceLocation)
	}
	return time.Date(y, m, d+1, 0, 0, 0, 0, announceLocation)
}

// growthEdges returns the Pacific bucket boundaries covering [since, until):
// since floored to its bucket's start, until ceiled to the next boundary
// (unchanged when already on one). Built with time.Date, so a DST day is 23
// or 25 hours. More than maxGrowthBuckets buckets is an error.
func growthEdges(since, until time.Time, bucket string) ([]time.Time, error) {
	if !since.Before(until) {
		return nil, fmt.Errorf("since must be before until")
	}
	edges := []time.Time{growthFloor(since, bucket)}
	for edges[len(edges)-1].Before(until) {
		if len(edges) > maxGrowthBuckets {
			return nil, fmt.Errorf("the range is at most %d buckets; use a larger bucket", maxGrowthBuckets)
		}
		edges = append(edges, growthNext(edges[len(edges)-1], bucket))
	}
	return edges, nil
}

func (op *subscriberOp) growth(ctx context.Context, in subscriberGrowthIn) (subscriberGrowthView, error) {
	bad := func(field, msg string) (subscriberGrowthView, error) {
		return subscriberGrowthView{}, api.Validation(map[string]string{field: msg})
	}
	bucket := "day"
	if in.Bucket != nil && strings.TrimSpace(*in.Bucket) != "" {
		bucket = strings.ToLower(strings.TrimSpace(*in.Bucket))
	}
	if bucket != "day" && bucket != "week" && bucket != "month" {
		return bad("bucket", "bucket must be day, week or month")
	}
	now := op.now()
	until := now
	if in.Until != nil {
		u, err := time.Parse(time.RFC3339, *in.Until)
		if err != nil {
			return bad("until", "until must be an RFC 3339 time, e.g. 2026-11-01T00:00:00-07:00")
		}
		until = u
	}
	var since time.Time
	switch bucket {
	case "week":
		since = until.AddDate(0, 0, -7*12)
	case "month":
		since = until.AddDate(0, -12, 0)
	default:
		since = until.AddDate(0, 0, -30)
	}
	if in.Since != nil {
		s, err := time.Parse(time.RFC3339, *in.Since)
		if err != nil {
			return bad("since", "since must be an RFC 3339 time, e.g. 2026-11-01T00:00:00-07:00")
		}
		since = s
	}
	edges, err := growthEdges(since, until, bucket)
	if err != nil {
		return bad("since", err.Error())
	}
	raw, err := op.subs.GrowthBuckets(ctx, edges)
	if err != nil {
		return subscriberGrowthView{}, err
	}
	return growthView(bucket, edges, raw, now), nil
}

func newSourceMap() map[string]int64 {
	m := make(map[string]int64, len(subscribers.SubscriberSources))
	for _, s := range subscribers.SubscriberSources {
		m[s] = 0
	}
	return m
}

// growthView assembles the response from the store's buckets.
func growthView(bucket string, edges []time.Time, raw []subscribers.GrowthBucket, now time.Time) subscriberGrowthView {
	v := subscriberGrowthView{
		Bucket: bucket, TimeZone: announceLocation.String(),
		Since:   edges[0].In(announceLocation).Format(time.RFC3339),
		Until:   edges[len(edges)-1].In(announceLocation).Format(time.RFC3339),
		Buckets: make([]subscriberGrowthBucket, 0, len(raw)),
		Total:   subscriberGrowthCounts{NewBySource: newSourceMap()},
	}
	for i, r := range raw {
		b := subscriberGrowthBucket{
			Start: edges[i].In(announceLocation).Format(time.RFC3339), End: edges[i+1].In(announceLocation).Format(time.RFC3339),
			Complete:  !edges[i+1].After(now),
			Confirmed: r.Confirmed, Imported: r.Imported, New: r.Confirmed + r.Imported,
			Unsubscribed: r.Unsubscribed, Bounced: r.Bounced, Complained: r.Complained,
			Lost: r.Unsubscribed + r.Bounced + r.Complained, ActiveAtEnd: r.ActiveAtEnd,
			NewBySource: newSourceMap(),
		}
		b.Net = b.New - b.Lost
		for k, n := range r.NewBySource {
			b.NewBySource[k] = n
			v.Total.NewBySource[k] += n
		}
		t := &v.Total
		t.Confirmed += b.Confirmed
		t.Imported += b.Imported
		t.New += b.New
		t.Unsubscribed += b.Unsubscribed
		t.Bounced += b.Bounced
		t.Complained += b.Complained
		t.Lost += b.Lost
		t.Net += b.Net
		v.Buckets = append(v.Buckets, b)
	}
	if len(v.Buckets) > 0 {
		v.ActiveAtStart = v.Buckets[0].ActiveAtEnd - v.Buckets[0].Net
		v.ActiveAtEnd = v.Buckets[len(v.Buckets)-1].ActiveAtEnd
	}
	noun := bucket + "s"
	if len(v.Buckets) == 1 {
		noun = bucket
	}
	v.Summary = fmt.Sprintf("%d %s: %d new, %d lost, net %+d; %d → %d active.",
		len(v.Buckets), noun, v.Total.New, v.Total.Lost, v.Total.Net, v.ActiveAtStart, v.ActiveAtEnd)
	return v
}
