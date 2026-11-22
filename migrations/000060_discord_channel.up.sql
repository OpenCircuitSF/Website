-- #0739: Discord is a third automatic posting channel, posted through one
-- channel webhook. Widens two CHECKs on tables production has applied
-- (000037, 000052), so it is a new migration rather than an edit.
-- outreach_posts.channel is deliberately unchecked (000032), so event
-- outreach needs nothing here.
ALTER TABLE guide_posts DROP CONSTRAINT guide_posts_channel_check;
ALTER TABLE guide_posts ADD CONSTRAINT guide_posts_channel_check
    CHECK (channel IN ('bluesky','mastodon','discord'));
ALTER TABLE outreach_connection_values DROP CONSTRAINT outreach_connection_values_key_check;
ALTER TABLE outreach_connection_values ADD CONSTRAINT outreach_connection_values_key_check CHECK (key IN (
    'shortlinks_base_url', 'shortlinks_api_token',
    'bluesky_handle', 'bluesky_app_password', 'bluesky_pds_url',
    'mastodon_base_url', 'mastodon_token',
    'discord_webhook_url'));
