package outreach

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ListingSource is one listing site an event can be put on (#0758): Luma,
// Meetup or Eventbrite. Each gets one ShortLink per event, pasted once into
// the event's listing there.
type ListingSource struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// listingSources is the fixed list, in display order. The database column is
// plain TEXT with no CHECK, so a fourth site is a one-line change here.
var listingSources = []ListingSource{
	{Name: "luma", Label: "Luma"},
	{Name: "meetup", Label: "Meetup"},
	{Name: "eventbrite", Label: "Eventbrite"},
}

// DefaultListingSource is the source used when a caller names none.
const DefaultListingSource = "luma"

// ListingUTMMedium is utm_medium on every listing link.
const ListingUTMMedium = "referral"

// ListingSources returns a copy of the listing sites in display order.
func ListingSources() []ListingSource {
	return append([]ListingSource(nil), listingSources...)
}

// ListingSourceByName finds a listing site by its exact (lower-case) name.
func ListingSourceByName(name string) (ListingSource, bool) {
	for _, s := range listingSources {
		if s.Name == name {
			return s, true
		}
	}
	return ListingSource{}, false
}

// ListingDestinationURL is the event URL a listing link points at. Keys are
// sorted (url.Values.Encode), so the result is deterministic, which
// ShortLinks' de-duplication on destination depends on.
func ListingDestinationURL(siteBaseURL, slug string, src ListingSource) string {
	q := url.Values{}
	q.Set("utm_source", src.Name)
	q.Set("utm_medium", ListingUTMMedium)
	q.Set("utm_campaign", slug)
	return strings.TrimRight(siteBaseURL, "/") + "/events/" + slug + "?" + q.Encode()
}

// ListingLink is one row of outreach_listing_links (#0758).
type ListingLink struct {
	ID         int64
	OutreachID int64
	Source     string
	Key        string
	ShortURL   string
	CreatedAt  time.Time
}

const listingLinkCols = `id, outreach_id, source, short_link_key, short_url, created_at`

func scanListingLink(row pgx.Row) (ListingLink, error) {
	var l ListingLink
	err := row.Scan(&l.ID, &l.OutreachID, &l.Source, &l.Key, &l.ShortURL, &l.CreatedAt)
	return l, err
}

// ListListingLinks returns an outreach's listing links in id order, never nil.
func (s *Store) ListListingLinks(ctx context.Context, outreachID int64) ([]ListingLink, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+listingLinkCols+` FROM outreach_listing_links WHERE outreach_id = $1 ORDER BY id`, outreachID)
	if err != nil {
		return nil, fmt.Errorf("outreach: list listing links: %w", err)
	}
	defer rows.Close()
	out := []ListingLink{}
	for rows.Next() {
		l, err := scanListingLink(rows)
		if err != nil {
			return nil, fmt.Errorf("outreach: scan listing link: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetListingLink returns the outreach's link for a source, or ErrNotFound.
func (s *Store) GetListingLink(ctx context.Context, outreachID int64, source string) (ListingLink, error) {
	l, err := scanListingLink(s.pool.QueryRow(ctx,
		`SELECT `+listingLinkCols+` FROM outreach_listing_links WHERE outreach_id = $1 AND source = $2`,
		outreachID, source))
	if errors.Is(err, pgx.ErrNoRows) {
		return ListingLink{}, ErrNotFound
	}
	if err != nil {
		return ListingLink{}, fmt.Errorf("outreach: get listing link: %w", err)
	}
	return l, nil
}

// InsertListingLink records the outreach's link for a source. When the pair
// already has one the existing row is returned with created=false.
func (s *Store) InsertListingLink(ctx context.Context, outreachID int64, source, key, shortURL string) (ListingLink, bool, error) {
	l, err := scanListingLink(s.pool.QueryRow(ctx, `
		WITH k AS (
		  INSERT INTO outreach_listing_links (outreach_id, source, short_link_key, short_url)
		  VALUES ($1, $2, $3, $4)
		  ON CONFLICT ON CONSTRAINT outreach_listing_links_source_unique DO NOTHING
		  RETURNING *)
		SELECT `+listingLinkCols+` FROM k`, outreachID, source, key, shortURL))
	if err == nil {
		return l, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ListingLink{}, false, fmt.Errorf("outreach: insert listing link: %w", err)
	}
	l, err = s.GetListingLink(ctx, outreachID, source)
	return l, false, err
}

// ListListingLinksByOutreach returns the listing links of several outreaches,
// keyed by outreach id; an id with no rows is absent.
func (s *Store) ListListingLinksByOutreach(ctx context.Context, outreachIDs []int64) (map[int64][]ListingLink, error) {
	out := map[int64][]ListingLink{}
	if len(outreachIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT `+listingLinkCols+` FROM outreach_listing_links WHERE outreach_id = ANY($1) ORDER BY id`, outreachIDs)
	if err != nil {
		return nil, fmt.Errorf("outreach: list listing links by outreach: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		l, err := scanListingLink(rows)
		if err != nil {
			return nil, fmt.Errorf("outreach: scan listing link: %w", err)
		}
		out[l.OutreachID] = append(out[l.OutreachID], l)
	}
	return out, rows.Err()
}
