-- #0758: one ShortLink per (outreach, listing source), pasted into the event's
-- listing on Luma, Meetup or Eventbrite. Kept apart from outreach_links, whose
-- readers assume every row is an Outreach channel slot. source is validated in
-- code (internal/outreach/listings.go), not by a CHECK, so a new listing site
-- needs no migration.
CREATE TABLE outreach_listing_links (
    id             BIGSERIAL PRIMARY KEY,
    outreach_id    BIGINT NOT NULL REFERENCES outreach(id) ON DELETE CASCADE,
    source         TEXT NOT NULL,
    short_link_key TEXT NOT NULL,
    short_url      TEXT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT outreach_listing_links_source_unique UNIQUE (outreach_id, source)
);
