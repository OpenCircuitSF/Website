package feed

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
)

// textRow is the part of a sent row the item's text comes from.
type textRow struct {
	channel  string
	body     string
	shortURL string
}

// pickText chooses whose copy the item shows: mastodon, then bluesky, then
// discord, then any other channel in outreach.Channels() order.
func pickText(rows []textRow) (textRow, bool) {
	order := []string{"mastodon", "bluesky", "discord"}
	for _, ch := range outreach.Channels() {
		if ch.Name != "mastodon" && ch.Name != "bluesky" && ch.Name != "discord" {
			order = append(order, ch.Name)
		}
	}
	for _, name := range order {
		for _, r := range rows {
			if r.channel == name {
				return r, true
			}
		}
	}
	return textRow{}, false
}

var manyNewlines = regexp.MustCompile(`\n{3,}`)

// cleanText takes the short link out of body. A line that is only the short
// link (or another link on its host) is removed; any other occurrence is
// replaced by direct, or removed when direct is empty.
func cleanText(body, shortURL, direct string) string {
	if shortURL != "" {
		var pats []string
		pats = append(pats, regexp.QuoteMeta(shortURL))
		if u, err := url.Parse(shortURL); err == nil && u.Host != "" {
			pats = append(pats, `https?://`+regexp.QuoteMeta(u.Host)+`/[A-Za-z0-9_\-/]*`)
		}
		re := regexp.MustCompile(strings.Join(pats, "|"))
		lines := strings.Split(body, "\n")
		out := lines[:0]
		for _, ln := range lines {
			t := strings.TrimSpace(ln)
			if t != "" && re.ReplaceAllString(t, "") == "" && len(re.FindAllString(t, -1)) == 1 {
				continue
			}
			out = append(out, re.ReplaceAllString(ln, direct))
		}
		body = strings.Join(out, "\n")
	}
	body = manyNewlines.ReplaceAllString(body, "\n\n")
	return strings.TrimSpace(body)
}

var hashtagPattern = regexp.MustCompile(`(?:^|\s)#([\p{L}\p{N}_]+)`)

// hashtags returns text's hashtags without '#', as written, deduplicated
// case-insensitively in first-seen order. Never nil.
func hashtags(text string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, m := range hashtagPattern.FindAllStringSubmatch(text, -1) {
		k := strings.ToLower(m[1])
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, m[1])
	}
	return out
}
