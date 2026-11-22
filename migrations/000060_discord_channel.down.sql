-- #0739: reverse 000060. Discord guide posts and a saved webhook URL cannot
-- survive the narrower CHECKs, so they are deleted first (engagement rows
-- cascade). outreach_posts rows are left: that column is unchecked.
DELETE FROM guide_posts WHERE channel = 'discord';
DELETE FROM outreach_connection_values WHERE key = 'discord_webhook_url';
ALTER TABLE guide_posts DROP CONSTRAINT guide_posts_channel_check;
ALTER TABLE guide_posts ADD CONSTRAINT guide_posts_channel_check
    CHECK (channel IN ('bluesky','mastodon'));
ALTER TABLE outreach_connection_values DROP CONSTRAINT outreach_connection_values_key_check;
ALTER TABLE outreach_connection_values ADD CONSTRAINT outreach_connection_values_key_check CHECK (key IN (
    'shortlinks_base_url', 'shortlinks_api_token',
    'bluesky_handle', 'bluesky_app_password', 'bluesky_pds_url',
    'mastodon_base_url', 'mastodon_token'));
