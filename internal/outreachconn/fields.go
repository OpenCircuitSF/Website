// Package outreachconn owns the outreach connection credentials (ShortLinks,
// Bluesky, Mastodon, Discord): their saved values, their precedence over environment
// variables, and the live clients built from them (#0564).
//
// A value saved here takes precedence over the matching environment variable,
// field by field. Secrets are write-only: no snapshot, log line, or audit
// entry ever carries one.
package outreachconn

import "github.com/brennanMKE/OpenCircuitSF/internal/bluesky"

// Connection groups.
const (
	GroupShortLinks = "shortlinks"
	GroupBluesky    = "bluesky"
	GroupMastodon   = "mastodon"
	GroupDiscord    = "discord"
)

// Field keys, as stored in outreach_connection_values.key.
const (
	KeyShortLinksBaseURL  = "shortlinks_base_url"
	KeyShortLinksAPIToken = "shortlinks_api_token"
	KeyBlueskyHandle      = "bluesky_handle"
	KeyBlueskyAppPassword = "bluesky_app_password"
	KeyBlueskyPDSURL      = "bluesky_pds_url"
	KeyMastodonBaseURL    = "mastodon_base_url"
	KeyMastodonToken      = "mastodon_token"
	KeyDiscordWebhookURL  = "discord_webhook_url"
)

// Field describes one configurable value.
type Field struct {
	Key, Group, EnvVar string
	Secret             bool
	Default            string
}

// Fields is in display order; the CHECK list in migration 000060 (which
// widened 000037's) must match it.
var Fields = []Field{
	{Key: KeyShortLinksBaseURL, Group: GroupShortLinks, EnvVar: "SHORTLINKS_BASE_URL"},
	{Key: KeyShortLinksAPIToken, Group: GroupShortLinks, EnvVar: "SHORTLINKS_API_TOKEN", Secret: true},
	{Key: KeyBlueskyHandle, Group: GroupBluesky, EnvVar: "BLUESKY_HANDLE"},
	{Key: KeyBlueskyAppPassword, Group: GroupBluesky, EnvVar: "BLUESKY_APP_PASSWORD", Secret: true},
	{Key: KeyBlueskyPDSURL, Group: GroupBluesky, EnvVar: "BLUESKY_PDS_URL", Default: bluesky.DefaultPDSURL},
	{Key: KeyMastodonBaseURL, Group: GroupMastodon, EnvVar: "MASTODON_BASE_URL"},
	{Key: KeyMastodonToken, Group: GroupMastodon, EnvVar: "MASTODON_TOKEN", Secret: true},
	// The webhook URL carries its token in the path, so the whole URL is a
	// secret (#0739).
	{Key: KeyDiscordWebhookURL, Group: GroupDiscord, EnvVar: "DISCORD_WEBHOOK_URL", Secret: true},
}

// Groups lists the group names in display order.
var Groups = []string{GroupShortLinks, GroupBluesky, GroupMastodon, GroupDiscord}

// FieldByKey returns the field with the given key.
func FieldByKey(key string) (Field, bool) {
	for _, f := range Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}
