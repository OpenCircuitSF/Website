package feed

import (
	"context"
	"reflect"
	"testing"
	"time"
)

const testShort = "https://go.example.org/u/abc123"

func TestCleanTextDropsShortLinkLine(t *testing.T) {
	body := "Learn to solder.\n\n" + testShort + "\n\n#electronics #SF"
	got := cleanText(body, testShort, "https://site.test/guides/solder")
	want := "Learn to solder.\n\n#electronics #SF"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCleanTextReplacesInlineShortLink(t *testing.T) {
	body := "Hack night Friday, sign up here: " + testShort + "\n\n#hacknight"
	got := cleanText(body, testShort, "https://site.test/events/hack-night")
	want := "Hack night Friday, sign up here: https://site.test/events/hack-night\n\n#hacknight"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := cleanText(body, testShort, ""); got != "Hack night Friday, sign up here: \n\n#hacknight" {
		t.Fatalf("no direct link: got %q", got)
	}
}

func TestCleanTextHandlesOtherLinksOnShortLinkHost(t *testing.T) {
	body := "See https://go.example.org/u/other9 now\nhttp://go.example.org/zzz\nend"
	got := cleanText(body, testShort, "https://site.test/x")
	want := "See https://site.test/x now\nend"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCleanTextKeepsUntrackedLink(t *testing.T) {
	body := "Thanks, Noisebridge!\n\nhttps://www.noisebridge.net/\n\n\n\n#thanks"
	got := cleanText(body, "", "https://www.noisebridge.net/")
	want := "Thanks, Noisebridge!\n\nhttps://www.noisebridge.net/\n\n#thanks"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestHashtags(t *testing.T) {
	got := hashtags("#Solder first #electronics, then #solder again a#b #SF_Bay\n#été")
	want := []string{"Solder", "electronics", "SF_Bay", "été"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := hashtags("none here"); got == nil || len(got) != 0 {
		t.Fatalf("want empty non-nil, got %#v", got)
	}
}

func TestPickTextPrefersMastodonThenBlueskyThenDiscord(t *testing.T) {
	rows := []textRow{{channel: "discord", body: "d"}, {channel: "bluesky", body: "b"}, {channel: "mastodon", body: "m"}}
	for _, c := range []struct {
		rows []textRow
		want string
	}{{rows, "m"}, {rows[:2], "b"}, {rows[:1], "d"}} {
		got, ok := pickText(c.rows)
		if !ok || got.body != c.want {
			t.Fatalf("got %q, want %q", got.body, c.want)
		}
	}
	if _, ok := pickText(nil); ok {
		t.Fatal("empty rows picked something")
	}
}

func TestAssignIDsSuffixesCollisionsOldestFirst(t *testing.T) {
	day := time.Date(2099, 3, 4, 18, 30, 0, 0, pacific)
	newer := &group{key: "g:b", kind: KindGuide, guideSlug: "soldering", rows: []sentRow{{postedAt: day.Add(time.Hour)}}}
	older := &group{key: "g:z", kind: KindGuide, guideSlug: "soldering", rows: []sentRow{{postedAt: day}}}
	tie := &group{key: "g:a", kind: KindGuide, guideSlug: "soldering", rows: []sentRow{{postedAt: day}}}
	note := &group{key: "g:n", kind: KindNote, rows: []sentRow{{postedAt: day}}}
	ev := &group{key: "e:1:announce", kind: KindEvent, wave: "announce", rows: []sentRow{{postedAt: day}}}
	ev.workshop.Slug = "hack-night"
	assignIDs([]*group{newer, older, tie, note, ev})
	for g, want := range map[*group]string{
		tie:   "soldering-2099-03-04",
		older: "soldering-2099-03-04-2",
		newer: "soldering-2099-03-04-3",
		note:  "note-2099-03-04-1830",
		ev:    "hack-night-announce",
	} {
		if g.id != want {
			t.Errorf("%s: got %q, want %q", g.key, g.id, want)
		}
	}
}

func TestCursorRoundTrip(t *testing.T) {
	c := Cursor{PostedAt: time.Date(2099, 1, 2, 3, 4, 5, 6, pacific), ID: "note-2099-01-02-0304"}
	got, err := DecodeCursor(c.Encode())
	if err != nil || !got.PostedAt.Equal(c.PostedAt) || got.ID != c.ID {
		t.Fatalf("got %+v, %v", got, err)
	}
	it := Item{ID: "x", PostedAt: c.PostedAt}
	if a := CursorAfter(it); a.ID != "x" || !a.PostedAt.Equal(c.PostedAt) {
		t.Fatalf("CursorAfter: %+v", a)
	}
}

func TestDecodeCursorRejectsGarbage(t *testing.T) {
	for _, s := range []string{"", "!!!", "bm8tbmV3bGluZQ", Cursor{ID: "a\nb"}.Encode(), "MjA5OS0wMS0wMgp4"} {
		if _, err := DecodeCursor(s); err != ErrBadCursor {
			t.Errorf("%q: got %v", s, err)
		}
	}
}

func TestNilStoreListsNothing(t *testing.T) {
	var s *Store
	items, err := s.List(context.Background(), nil, 10, "")
	if err != nil || items != nil {
		t.Fatalf("got %v, %v", items, err)
	}
	if _, err := s.List(context.Background(), nil, 10, "bogus"); err != ErrBadKind {
		t.Fatalf("bad kind: %v", err)
	}
}
