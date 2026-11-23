package db

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
)

// channelIconsTSPath is the posts feed's channel icon registry (#0746).
const channelIconsTSPath = "../../web/src/lib/channelIcons.ts"

// tsChannelIconEntry matches the head of one CHANNEL_ICONS entry, capturing
// its key and its publicPermalink value.
var tsChannelIconEntry = regexp.MustCompile(`(?m)^  ([a-z][a-z0-9_-]*): \{\n    label: '[^']*',\n    publicPermalink: (true|false),$`)

// TestChannelIconsCoverAutomaticChannels (#0746) asserts every automatic
// outreach channel has an entry in web/src/lib/channelIcons.ts, every entry
// names a known channel, and each entry's publicPermalink equals the Go
// channel's PublicPermalink. At runtime a missing icon falls back to a text
// chip, so this test is what makes a missing one visible before deploy.
func TestChannelIconsCoverAutomaticChannels(t *testing.T) {
	src, err := os.ReadFile(channelIconsTSPath)
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]bool{}
	for _, m := range tsChannelIconEntry.FindAllStringSubmatch(string(src), -1) {
		entries[m[1]] = m[2] == "true"
	}
	if len(entries) == 0 {
		t.Fatalf("%s: no entries found; has the file's shape changed?", channelIconsTSPath)
	}
	var missing []string
	for _, name := range outreach.AutomaticChannelNames() {
		if _, ok := entries[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Errorf("%s has no icon for automatic channel(s): %s", channelIconsTSPath, strings.Join(missing, ", "))
	}
	for name, public := range entries {
		c, ok := outreach.ChannelByName(name)
		if !ok {
			t.Errorf("%s: entry %q names no outreach channel", channelIconsTSPath, name)
			continue
		}
		if public != c.PublicPermalink {
			t.Errorf("%s: %s publicPermalink = %v, Go PublicPermalink = %v", channelIconsTSPath, name, public, c.PublicPermalink)
		}
	}
}
