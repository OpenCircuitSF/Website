-- #0780: a standalone post may carry one uploaded image, a /media/ path
-- from create_media_upload, with its alt text. Guide posts never do, and
-- alt text is required whenever there is an image (the rule #0572 applies
-- to event covers on Mastodon). An ALTER TABLE because 000052 and 000059
-- are frozen. image_path IS NOT NULL is spelled out: without it, alt text
-- with no image makes the regex NULL and the CHECK would pass.
ALTER TABLE guide_posts ADD COLUMN image_path TEXT;
ALTER TABLE guide_posts ADD COLUMN image_alt TEXT;
ALTER TABLE guide_posts ADD CONSTRAINT guide_posts_image_check
    CHECK ((image_path IS NULL AND image_alt IS NULL)
        OR (kind = 'standalone'
            AND image_path IS NOT NULL
            AND image_path ~ '^/media/[A-Za-z0-9][A-Za-z0-9._-]*$'
            AND length(image_path) <= 255
            AND image_alt IS NOT NULL
            AND btrim(image_alt) <> ''
            AND char_length(image_alt) <= 1500));
