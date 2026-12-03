package outreach

import (
	"context"
	"testing"
)

func TestListingSourcesFixedList(t *testing.T) {
	got := ListingSources()
	want := []string{"luma", "meetup", "eventbrite"}
	if len(got) != len(want) {
		t.Fatalf("got %d sources, want %d", len(got), len(want))
	}
	for i, s := range got {
		if s.Name != want[i] {
			t.Errorf("source %d = %q, want %q", i, s.Name, want[i])
		}
	}
	got[0].Name = "changed"
	if ListingSources()[0].Name != "luma" {
		t.Error("ListingSources returned the shared slice, not a copy")
	}
}

func TestListingSourceByName(t *testing.T) {
	if s, ok := ListingSourceByName("luma"); !ok || s.Label != "Luma" {
		t.Errorf("luma = %+v, %v", s, ok)
	}
	for _, n := range []string{"Luma", "", "twitter"} {
		if _, ok := ListingSourceByName(n); ok {
			t.Errorf("%q found, want not found", n)
		}
	}
}

func TestListingDestinationURL(t *testing.T) {
	src, _ := ListingSourceByName("luma")
	got := ListingDestinationURL("https://www.example.test/", "x", src)
	want := "https://www.example.test/events/x?utm_campaign=x&utm_medium=referral&utm_source=luma"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func seedListingOutreach(t *testing.T, s *Store) Outreach {
	t.Helper()
	w := seedWorkshop(t, s.pool)
	o, _, err := s.Create(context.Background(), w.ID, w.Slug)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestInsertListingLinkIsIdempotent(t *testing.T) {
	s := NewStore(testPool(t))
	ctx := context.Background()
	o := seedListingOutreach(t, s)
	a, created, err := s.InsertListingLink(ctx, o.ID, "luma", "k1", "https://go.example/u/k1")
	if err != nil || !created {
		t.Fatalf("first insert: %v created=%v", err, created)
	}
	b, created, err := s.InsertListingLink(ctx, o.ID, "luma", "k2", "https://go.example/u/k2")
	if err != nil || created {
		t.Fatalf("second insert: %v created=%v", err, created)
	}
	if b.ID != a.ID || b.Key != "k1" {
		t.Errorf("second insert returned %+v, want %+v", b, a)
	}
	m, created, err := s.InsertListingLink(ctx, o.ID, "meetup", "k3", "https://go.example/u/k3")
	if err != nil || !created || m.ID == a.ID {
		t.Fatalf("meetup insert: %+v %v %v", m, created, err)
	}
	all, err := s.ListListingLinks(ctx, o.ID)
	if err != nil || len(all) != 2 || all[0].ID != a.ID || all[1].ID != m.ID {
		t.Errorf("list = %+v err=%v", all, err)
	}
}

func TestListListingLinksByOutreach(t *testing.T) {
	s := NewStore(testPool(t))
	ctx := context.Background()
	o1, o2, o3 := seedListingOutreach(t, s), seedListingOutreach(t, s), seedListingOutreach(t, s)
	if _, _, err := s.InsertListingLink(ctx, o1.ID, "luma", "a", "u/a"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.InsertListingLink(ctx, o2.ID, "meetup", "b", "u/b"); err != nil {
		t.Fatal(err)
	}
	m, err := s.ListListingLinksByOutreach(ctx, []int64{o1.ID, o2.ID, o3.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(m[o1.ID]) != 1 || m[o1.ID][0].Source != "luma" || len(m[o2.ID]) != 1 || m[o2.ID][0].Source != "meetup" {
		t.Errorf("map = %+v", m)
	}
	if _, ok := m[o3.ID]; ok {
		t.Error("outreach with no rows present in map")
	}
}
