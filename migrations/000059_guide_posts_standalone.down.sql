-- #0738: standalone posts cannot survive the narrower table; their
-- engagement rows cascade, and a leftover outbound_queue row finds no post
-- and is marked done by the publisher.
DELETE FROM guide_posts WHERE kind = 'standalone';
ALTER TABLE guide_posts DROP CONSTRAINT guide_posts_tracked_check;
ALTER TABLE guide_posts DROP CONSTRAINT guide_posts_link_url_check;
ALTER TABLE guide_posts DROP CONSTRAINT guide_posts_kind_shape_check;
ALTER TABLE guide_posts DROP CONSTRAINT guide_posts_kind_check;
ALTER TABLE guide_posts DROP CONSTRAINT guide_posts_link_check;
ALTER TABLE guide_posts ADD CONSTRAINT guide_posts_link_check
    CHECK (status = 'draft' OR short_url IS NOT NULL);
ALTER TABLE guide_posts ALTER COLUMN destination_url SET NOT NULL;
ALTER TABLE guide_posts DROP COLUMN tracked;
ALTER TABLE guide_posts DROP COLUMN link_url;
ALTER TABLE guide_posts DROP COLUMN kind;
