package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/apitokens"
	"github.com/brennanMKE/OpenCircuitSF/internal/interests"
	"github.com/brennanMKE/OpenCircuitSF/internal/subscribers"
)

type fakeSubscriberStats struct {
	status     map[string]int64
	c, i, u    int64
	growthFrom time.Time
	interest   []subscribers.InterestCount
	buckets    func(edges []time.Time) []subscribers.GrowthBucket
	gotEdges   []time.Time
}

func (f *fakeSubscriberStats) StatusCounts(context.Context) (map[string]int64, error) {
	return f.status, nil
}
func (f *fakeSubscriberStats) Growth30Days(_ context.Context, since time.Time) (int64, int64, int64, error) {
	f.growthFrom = since
	return f.c, f.i, f.u, nil
}
func (f *fakeSubscriberStats) ActiveInterestCounts(context.Context) ([]subscribers.InterestCount, error) {
	return f.interest, nil
}
func (f *fakeSubscriberStats) GrowthBuckets(_ context.Context, edges []time.Time) ([]subscribers.GrowthBucket, error) {
	f.gotEdges = edges
	if f.buckets != nil {
		return f.buckets(edges), nil
	}
	out := make([]subscribers.GrowthBucket, len(edges)-1)
	for i := range out {
		out[i].NewBySource = map[string]int64{}
	}
	return out, nil
}

type fakeInterestList []interests.Interest

func (f fakeInterestList) ListAll(context.Context) ([]interests.Interest, error) { return f, nil }

func pt(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func str(s string) *string { return &s }

func validationField(t *testing.T, err error) string {
	t.Helper()
	var ae *api.Error
	if !errors.As(err, &ae) || ae.Code != api.CodeValidation {
		t.Fatalf("err = %v, want a validation error", err)
	}
	for k := range ae.Fields {
		return k
	}
	return ""
}

func TestGrowthEdgesPacific(t *testing.T) {
	// day across the 2026-11-01 fall-back: a 25-hour bucket.
	e, err := growthEdges(pt(t, "2026-11-01T05:00:00-07:00"), pt(t, "2026-11-02T00:00:00-08:00"), "day")
	if err != nil {
		t.Fatal(err)
	}
	if len(e) != 2 || e[1].Sub(e[0]) != 25*time.Hour {
		t.Fatalf("day edges %v, want one 25h bucket", e)
	}
	if got := e[0].Format(time.RFC3339); got != "2026-11-01T00:00:00-07:00" {
		t.Errorf("floored since = %s", got)
	}
	// week floors a Wednesday to Monday 00:00 PT, ceils until.
	e, err = growthEdges(pt(t, "2026-11-18T13:00:00-08:00"), pt(t, "2026-11-25T01:00:00-08:00"), "week")
	if err != nil {
		t.Fatal(err)
	}
	if got := e[0].Format(time.RFC3339); got != "2026-11-16T00:00:00-08:00" || len(e) != 3 || e[2].Format(time.RFC3339) != "2026-11-30T00:00:00-08:00" {
		t.Errorf("week edges %v", e)
	}
	// month across the 2026-03-08 spring-forward.
	e, err = growthEdges(pt(t, "2026-03-05T00:00:00-08:00"), pt(t, "2026-04-01T00:00:00-07:00"), "month")
	if err != nil {
		t.Fatal(err)
	}
	if len(e) != 2 || e[0].Format(time.RFC3339) != "2026-03-01T00:00:00-08:00" || e[1].Format(time.RFC3339) != "2026-04-01T00:00:00-07:00" {
		t.Errorf("month edges %v (until on a boundary must be unchanged)", e)
	}
}

func TestSubscriberGrowthValidation(t *testing.T) {
	op := &subscriberOp{subs: &fakeSubscriberStats{}, now: func() time.Time { return pt(t, "2026-11-22T14:05:00-08:00") }}
	ctx := context.Background()
	for _, c := range []struct {
		in    subscriberGrowthIn
		field string
	}{
		{subscriberGrowthIn{Bucket: str("year")}, "bucket"},
		{subscriberGrowthIn{Since: str("yesterday")}, "since"},
		{subscriberGrowthIn{Until: str("soon")}, "until"},
		{subscriberGrowthIn{Since: str("2026-11-22T00:00:00-08:00"), Until: str("2026-11-22T00:00:00-08:00")}, "since"},
		{subscriberGrowthIn{Since: str("2025-11-20T00:00:00-08:00"), Until: str("2026-11-22T00:00:00-08:00")}, "since"}, // 367 days
	} {
		_, err := op.growth(ctx, c.in)
		if got := validationField(t, err); got != c.field {
			t.Errorf("%+v: field %q, want %q", c.in, got, c.field)
		}
	}
	v, err := op.growth(ctx, subscriberGrowthIn{Since: str("2025-11-21T00:00:00-08:00"), Until: str("2026-11-22T00:00:00-08:00")})
	if err != nil || len(v.Buckets) != 366 {
		t.Errorf("366 day buckets: err %v, %d buckets", err, len(v.Buckets))
	}
}

func TestSubscriberGrowthDefaults(t *testing.T) {
	now := pt(t, "2026-11-22T14:05:00-08:00")
	op := &subscriberOp{subs: &fakeSubscriberStats{}, now: func() time.Time { return now }}
	v, err := op.growth(context.Background(), subscriberGrowthIn{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Bucket != "day" || v.Until != "2026-11-23T00:00:00-08:00" || len(v.Buckets) != 31 || v.TimeZone != "America/Los_Angeles" {
		t.Errorf("default day: bucket %s until %s, %d buckets", v.Bucket, v.Until, len(v.Buckets))
	}
	v, err = op.growth(context.Background(), subscriberGrowthIn{Bucket: str("week")})
	if err != nil {
		t.Fatal(err)
	}
	if v.Until != "2026-11-23T00:00:00-08:00" || len(v.Buckets) != 13 {
		t.Errorf("default week: until %s, %d buckets", v.Until, len(v.Buckets))
	}
}

func TestSubscriberGrowthTotalsAndActiveAtStart(t *testing.T) {
	now := pt(t, "2026-11-22T14:05:00-08:00")
	f := &fakeSubscriberStats{buckets: func(edges []time.Time) []subscribers.GrowthBucket {
		return []subscribers.GrowthBucket{
			{Confirmed: 3, Imported: 1, Unsubscribed: 1, ActiveAtEnd: 43, NewBySource: map[string]int64{"signup_form": 3, "import": 1}},
			{Confirmed: 2, Bounced: 1, Complained: 1, ActiveAtEnd: 43, NewBySource: map[string]int64{"api": 2}},
		}
	}}
	op := &subscriberOp{subs: f, now: func() time.Time { return now }}
	v, err := op.growth(context.Background(), subscriberGrowthIn{Since: str("2026-11-21T09:00:00-08:00"), Until: str("2026-11-22T10:00:00-08:00")})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Buckets) != 2 || !v.Buckets[0].Complete || v.Buckets[1].Complete {
		t.Fatalf("buckets %+v", v.Buckets)
	}
	b0 := v.Buckets[0]
	if b0.New != 4 || b0.Lost != 1 || b0.Net != 3 || v.Buckets[1].Lost != 2 || v.Buckets[1].Net != 0 {
		t.Errorf("bucket math %+v / %+v", b0, v.Buckets[1])
	}
	if v.ActiveAtStart != 40 || v.ActiveAtEnd != 43 {
		t.Errorf("active %d → %d, want 40 → 43", v.ActiveAtStart, v.ActiveAtEnd)
	}
	tot := v.Total
	if tot.New != 6 || tot.Lost != 3 || tot.Net != 3 || tot.NewBySource["api"] != 2 || tot.NewBySource["admin_manual"] != 0 || len(tot.NewBySource) != 4 {
		t.Errorf("total %+v", tot)
	}
	if v.Summary != "2 days: 6 new, 3 lost, net +3; 40 → 43 active." {
		t.Errorf("summary %q", v.Summary)
	}
}

func TestSubscriberSummaryZeroFillsInterests(t *testing.T) {
	now := pt(t, "2026-11-22T14:05:00-08:00")
	f := &fakeSubscriberStats{
		status: map[string]int64{"active": 57, "pending": 4, "unsubscribed": 6, "bounced": 1, "complained": 0},
		c:      5, u: 1,
		interest: []subscribers.InterestCount{{Slug: "esp32", Name: "ESP32", Count: 31}},
	}
	op := &subscriberOp{subs: f, now: func() time.Time { return now }, interests: fakeInterestList{
		{Slug: "leds", Name: "LEDs", SortOrder: 1, Active: true},
		{Slug: "old", Name: "Old", SortOrder: 0, Active: false},
		{Slug: "esp32", Name: "ESP32", SortOrder: 2, Active: true},
		{Slug: "audio", Name: "Audio", SortOrder: 0, Active: true},
	}}
	v, err := op.summary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range v.Interests {
		got = append(got, i.Slug)
	}
	if strings.Join(got, ",") != "esp32,audio,leds" || v.Interests[1].ActiveSubscribers != 0 {
		t.Errorf("interests %+v", v.Interests)
	}
	if v.Last30Days.Net != 4 || !f.growthFrom.Equal(now.Add(-720*time.Hour)) || v.Last30Days.Since != "2026-10-23T15:05:00-07:00" {
		t.Errorf("last_30_days %+v (store since %v)", v.Last30Days, f.growthFrom)
	}
	if v.Summary != "57 active subscribers, 4 pending. Last 30 days: 5 confirmed, 0 imported, 1 unsubscribed, net +4." {
		t.Errorf("summary %q", v.Summary)
	}
	op.interests = fakeInterestList{}
	if v, _ := op.summary(context.Background()); v.Interests == nil {
		t.Error("interests is nil, want []")
	}
}

// subscriberResponseKeys is every JSON key #0741's two responses may carry,
// written out rather than derived from the structs, so an added field fails
// here until someone decides it is not personal data.
var subscriberResponseKeys = map[string]bool{
	"as_of": true, "active": true, "pending": true, "unsubscribed": true, "bounced": true, "complained": true,
	"last_30_days": true, "since": true, "confirmed": true, "imported": true, "net": true,
	"interests": true, "slug": true, "name": true, "active_subscribers": true, "summary": true,
	"bucket": true, "time_zone": true, "until": true, "active_at_start": true, "active_at_end": true,
	"buckets": true, "start": true, "end": true, "complete": true, "new": true, "lost": true,
	"new_by_source": true, "signup_form": true, "import": true, "admin_manual": true, "api": true, "total": true,
}

func walkJSONKeys(t *testing.T, v any, path string) {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !subscriberResponseKeys[k] {
				t.Errorf("%s.%s is not on the allow-list", path, k)
			}
			walkJSONKeys(t, x[k], path+"."+k)
		}
	case []any:
		for _, e := range x {
			walkJSONKeys(t, e, path+"[]")
		}
	case string:
		if strings.Contains(x, "@") {
			t.Errorf("%s = %q contains @", path, x)
		}
	}
}

func TestSubscriberOpsReturnNoPersonalData(t *testing.T) {
	now := pt(t, "2026-11-22T14:05:00-08:00")
	f := &fakeSubscriberStats{
		status: map[string]int64{"active": 1, "pending": 1, "unsubscribed": 1, "bounced": 1, "complained": 1},
		c:      1, i: 1, u: 1,
		interest: []subscribers.InterestCount{{Slug: "esp32", Name: "ESP32", Count: 1}},
		buckets: func(edges []time.Time) []subscribers.GrowthBucket {
			out := make([]subscribers.GrowthBucket, len(edges)-1)
			for i := range out {
				out[i] = subscribers.GrowthBucket{Confirmed: 1, Imported: 1, Unsubscribed: 1, Bounced: 1, Complained: 1, ActiveAtEnd: 9,
					NewBySource: map[string]int64{"signup_form": 1, "import": 1}}
			}
			return out
		},
	}
	op := &subscriberOp{subs: f, now: func() time.Time { return now },
		interests: fakeInterestList{{Slug: "esp32", Name: "ESP32", Active: true}}}
	s, err := op.summary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	g, err := op.growth(context.Background(), subscriberGrowthIn{Bucket: str("week")})
	if err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]any{"summary": s, "growth": g} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var tree any
		if err := json.Unmarshal(raw, &tree); err != nil {
			t.Fatal(err)
		}
		walkJSONKeys(t, tree, name)
	}
}

func TestSubscriberOpsAreReadOnlyEngagementRead(t *testing.T) {
	ops := subscriberOperations(V1Deps{})
	if len(ops) != 2 {
		t.Fatalf("%d ops", len(ops))
	}
	for _, op := range ops {
		if op.Method != "GET" || op.Scope != apitokens.ScopeEngagementRead || op.Destructive || op.PublicEffect != "" {
			t.Errorf("%s: method %s scope %s destructive %v public %v", op.Name, op.Method, op.Scope, op.Destructive, op.PublicEffect)
		}
	}
}
