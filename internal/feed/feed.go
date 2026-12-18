// Package feed is the read model for the posts feed (#0744, umbrella
// #0743): every social post the site has sent, one item per post rather than
// one row per channel. A guide or standalone post's per-channel guide_posts
// rows fold by post_group; an event's outreach_posts rows fold by outreach
// and wave. Items carry direct links only: no short link, no UTM tags.
//
// "Feed" alone means the newsletter Atom feed elsewhere in this codebase;
// this package is the posts feed.
package feed

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Kind is an item's kind.
type Kind string

const (
	KindEvent Kind = "event"
	KindGuide Kind = "guide"
	KindNote  Kind = "note"
)

var (
	// ErrBadCursor is a before cursor that DecodeCursor cannot read.
	ErrBadCursor = errors.New("feed: bad cursor")
	// ErrBadKind is a kind filter other than "", event, guide or note.
	ErrBadKind = errors.New("feed: bad kind")
)

// Item is one sent post.
type Item struct {
	ID       string    `json:"id"`
	Kind     Kind      `json:"kind"`
	PostedAt time.Time `json:"posted_at"`
	Text     string    `json:"text"`
	Hashtags []string  `json:"hashtags"`
	Link     *Link     `json:"link"`
	Image    *Image    `json:"image,omitempty"`
	Channels []Channel `json:"channels"`
}

// Link is the item's direct destination.
type Link struct {
	URL      string `json:"url"`
	Title    string `json:"title"`
	ImageURL string `json:"image_url,omitempty"`
	ImageAlt string `json:"image_alt,omitempty"`
}

// Image is a picture posted with a note (#0780).
type Image struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
}

// Channel is one channel the item went out on. URL is the public permalink,
// nil when the channel has none anyone can open (Discord).
type Channel struct {
	Name  string  `json:"name"`
	Label string  `json:"label"`
	URL   *string `json:"url"`
}

// Cursor marks a position in the feed's order (PostedAt desc, ID desc).
type Cursor struct {
	PostedAt time.Time
	ID       string
}

// Encode is unpadded base64url of the RFC 3339 time, a newline, and the id.
func (c Cursor) Encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.PostedAt.UTC().Format(time.RFC3339Nano) + "\n" + c.ID))
}

// DecodeCursor reads what Encode wrote, or returns ErrBadCursor.
func DecodeCursor(s string) (Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, ErrBadCursor
	}
	at, id, ok := strings.Cut(string(b), "\n")
	if !ok || id == "" || strings.Contains(id, "\n") {
		return Cursor{}, ErrBadCursor
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return Cursor{}, ErrBadCursor
	}
	return Cursor{PostedAt: t, ID: id}, nil
}

// CursorAfter is the cursor for the page that follows it.
func CursorAfter(it Item) Cursor { return Cursor{PostedAt: it.PostedAt, ID: it.ID} }

// ahead reports whether a sorts ahead of b in the feed's order.
func ahead(aAt time.Time, aID string, bAt time.Time, bID string) bool {
	if !aAt.Equal(bAt) {
		return aAt.After(bAt)
	}
	return aID > bID
}

var pacific = mustLoad("America/Los_Angeles")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(fmt.Sprintf("feed: load location %q: %v", name, err))
	}
	return loc
}
