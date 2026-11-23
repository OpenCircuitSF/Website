DROP INDEX IF EXISTS idx_outreach_posts_feed;
DROP INDEX IF EXISTS idx_guide_posts_feed;
ALTER TABLE outreach_posts DROP COLUMN IF EXISTS feed_hidden;
ALTER TABLE guide_posts DROP COLUMN IF EXISTS feed_hidden;
ALTER TABLE guide_posts DROP COLUMN IF EXISTS post_group;
