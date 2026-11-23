-- #0744 (part of #0743): the posts feed's read model.
-- guide_posts.post_group ties together the per-channel rows one create
-- makes; existing rows are backfilled from (kind, guide_slug,
-- campaign_slug, scheduled_at). feed_hidden lets an admin keep a sent
-- post out of the public feed. Both tables are already in production,
-- so this is ALTER TABLE only.

ALTER TABLE guide_posts ADD COLUMN post_group TEXT;

UPDATE guide_posts g SET post_group = 'legacy-' || m.first_id
  FROM (SELECT id, min(id) OVER (PARTITION BY kind, guide_slug, campaign_slug, scheduled_at) AS first_id
          FROM guide_posts WHERE scheduled_at IS NOT NULL) m
 WHERE g.id = m.id;

UPDATE guide_posts SET post_group = 'legacy-' || id WHERE post_group IS NULL;

ALTER TABLE guide_posts ALTER COLUMN post_group SET DEFAULT gen_random_uuid()::text;
ALTER TABLE guide_posts ALTER COLUMN post_group SET NOT NULL;

ALTER TABLE guide_posts ADD COLUMN feed_hidden BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE outreach_posts ADD COLUMN feed_hidden BOOLEAN NOT NULL DEFAULT false;

CREATE INDEX idx_guide_posts_feed ON guide_posts (posted_at DESC) WHERE status = 'posted';
CREATE INDEX idx_outreach_posts_feed ON outreach_posts (posted_at DESC) WHERE status = 'posted';
