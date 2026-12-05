-- #0759: reverses 000064_api_tokens_newsletter_scopes.up.sql. Restoring
-- 000056's scope CHECK fails while any token carries a newsletter scope added
-- by 000064; the file runs as one implicit transaction, so that failure
-- changes no schema or row. golang-migrate still records version 63 dirty, so
-- recover with `migrate force 64`, delete those tokens by hand, and run the
-- down again. The refusal is deliberate: a down migration should not destroy
-- tokens an admin created.
ALTER TABLE api_tokens DROP CONSTRAINT api_tokens_scopes_check;

ALTER TABLE api_tokens ADD CONSTRAINT api_tokens_scopes_check
    CHECK (cardinality(scopes) > 0 AND scopes <@ ARRAY[
        'engagement:read',
        'guides:read',
        'guide_posts:read',
        'guide_posts:write',
        'events:read',
        'events:write',
        'venues:read',
        'outreach:read',
        'outreach:write',
        'media:read',
        'media:write'
    ]::text[]);
