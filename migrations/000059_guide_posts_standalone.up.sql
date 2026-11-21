-- #0738: standalone social posts (not about an event or a guide) are
-- guide_posts rows with kind 'standalone', so they share the guide-post
-- publisher, length checks, engagement table and admin routes. A standalone
-- row has guide_slug '' and an optional link_url; tracked says whether a
-- short link is minted for it (destination_url is then set) or the URL stays
-- as written. A guide row is always tracked and never has link_url.
ALTER TABLE guide_posts ADD COLUMN kind TEXT NOT NULL DEFAULT 'guide';
ALTER TABLE guide_posts ADD COLUMN link_url TEXT;
ALTER TABLE guide_posts ADD COLUMN tracked BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE guide_posts ALTER COLUMN destination_url DROP NOT NULL;
ALTER TABLE guide_posts ADD CONSTRAINT guide_posts_kind_check
    CHECK (kind IN ('guide','standalone'));
ALTER TABLE guide_posts ADD CONSTRAINT guide_posts_kind_shape_check
    CHECK ((kind = 'guide' AND guide_slug <> '' AND tracked AND link_url IS NULL)
        OR (kind = 'standalone' AND guide_slug = ''));
ALTER TABLE guide_posts ADD CONSTRAINT guide_posts_link_url_check
    CHECK (link_url IS NULL OR (link_url ~ '^https?://' AND length(link_url) <= 2048));
ALTER TABLE guide_posts ADD CONSTRAINT guide_posts_tracked_check
    CHECK ((tracked = (destination_url IS NOT NULL))
       AND (tracked OR short_link_key IS NULL)
       AND (kind = 'guide' OR NOT tracked OR link_url IS NOT NULL));
ALTER TABLE guide_posts DROP CONSTRAINT guide_posts_link_check;
ALTER TABLE guide_posts ADD CONSTRAINT guide_posts_link_check
    CHECK (status = 'draft' OR NOT tracked OR short_url IS NOT NULL);
