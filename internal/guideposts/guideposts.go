// Package guideposts schedules and sends social posts that link a topic
// guide (/guides/{slug}) to Bluesky and Mastodon (#0658, plan #0657). It is
// separate from workshop Outreach (internal/outreach) but reuses its channel
// list, length rules, platform clients and the outbound queue. Each post gets
// its own tracked ShortLinks link, minted while it is a draft (Linker), so
// the publisher never calls ShortLinks.
package guideposts

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/brennanMKE/OpenCircuitSF/internal/guides"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
)

// CampaignSlug is the ShortLinks campaign a draft's link is minted into when
// none is given. A later repost may name a new campaign so its clicks are
// counted apart.
const CampaignSlug = "guide-posts"

// LinkMeasuredAs stands in for the short link while a draft still holds the
// link token: a 12-character key, longer than ShortLinks' real 6, so a draft
// that passes here still fits once the real link is in. The v1 API reports it
// (list_channels, #0676) so a tool can size a post before creating it.
const LinkMeasuredAs = "https://go.opencircuitsf.com/u/XXXXXXXXXXXX"

// sampleShortURL is the package's own name for LinkMeasuredAs.
const sampleShortURL = LinkMeasuredAs

var campaignSlugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var (
	ErrNotFound        = errors.New("guideposts: post not found")
	ErrUnknownGuide    = errors.New("guideposts: not a topic guide")
	ErrPostLocked      = errors.New("guideposts: post is already posted")
	ErrPostInFlight    = errors.New("guideposts: post is being sent")
	ErrWrongStatus     = errors.New("guideposts: post is not in a state that allows this")
	ErrChannelUnknown  = errors.New("guideposts: unknown or manual channel")
	ErrNoLink          = errors.New("guideposts: post has no short link yet")
	ErrForeignLink     = errors.New("guideposts: ShortLinks returned a link for another destination")
	ErrBadCampaignSlug = errors.New("guideposts: campaign slug may use only lowercase letters, digits and single hyphens")
	ErrLinkRemoved     = errors.New("guideposts: the post must keep its short link")
	ErrLinkFixed       = errors.New("guideposts: the campaign is fixed once the post has its short link")
	// ErrNotDraft is DeleteDraft's answer for a post that exists but is not
	// a draft (#0686).
	ErrNotDraft = errors.New("guideposts: post is not a draft")
	// ErrBadLinkURL is a standalone post's link that is not a full http or
	// https URL (#0738).
	ErrBadLinkURL = errors.New("link must be a full http or https URL")
	// ErrTokenWithoutLink is a body holding the link token on a post with no
	// link (#0738).
	ErrTokenWithoutLink = errors.New("body has {link} but no link was given")
	// ErrWrongKind is an id-based operation for one kind of post given a
	// post of the other kind (#0738).
	ErrWrongKind = errors.New("guideposts: post is not of this kind")
	// ErrBadPostGroup is a post group that is not 8 to 64 lowercase letters,
	// digits and hyphens (#0744).
	ErrBadPostGroup = errors.New("guideposts: post_group may use only lowercase letters, digits and hyphens, 8 to 64 characters")
)

var postGroupPattern = regexp.MustCompile(`^[a-z0-9-]{8,64}$`)

// NewPostGroup returns a fresh post group (#0744): 32 lowercase hex
// characters. Whoever starts a multi-channel create picks one and passes it
// to every per-channel insert, so the posts feed folds them into one item.
func NewPostGroup() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("guideposts: crypto/rand: " + err.Error())
	}
	return hex.EncodeToString(b[:])
}

// NormalizePostGroup trims s. Empty means no group (the column default
// gives the row one of its own); anything else must match postGroupPattern.
func NormalizePostGroup(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if !postGroupPattern.MatchString(s) {
		return "", ErrBadPostGroup
	}
	return s, nil
}

// Post kinds (#0738). A guide post links a topic guide; a standalone post
// stands on its own, with an optional link.
const (
	KindGuide      = "guide"
	KindStandalone = "standalone"
)

// maxLinkURL bounds a standalone post's link.
const maxLinkURL = 2048

// BodyError is a post body that fails validation (too long, empty); the
// admin API answers it with 422 and its message.
type BodyError struct{ Err error }

func (e *BodyError) Error() string { return e.Err.Error() }
func (e *BodyError) Unwrap() error { return e.Err }

// maxClickDays bounds a campaign's stats window.
const maxClickDays = 366

// SuggestedCampaign is the campaign slug the admin form prefills: guides-
// plus the Pacific year and month of now.
func SuggestedCampaign(now time.Time) string {
	return "guides-" + outreach.PacificDate(now)[:7]
}

// ClickWindow is the stats window for a campaign whose first post was made at
// since: UTC midnight of since through UTC midnight after now, at most
// maxClickDays long.
func ClickWindow(since, now time.Time) (from, to time.Time) {
	s, n := since.UTC(), now.UTC()
	from = time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, time.UTC)
	to = time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	if to.Sub(from) > maxClickDays*24*time.Hour {
		from = to.AddDate(0, 0, -maxClickDays)
	}
	return from, to
}

// PostRef is post id's utm_content value, gp{id}.
func PostRef(id int64) string { return "gp" + strconv.FormatInt(id, 10) }

// StandaloneRef is standalone post id's utm_content value, sp{id}.
func StandaloneRef(id int64) string { return "sp" + strconv.FormatInt(id, 10) }

// Ref is p's utm_content value by its kind.
func Ref(p Post) string {
	if p.Kind == KindStandalone {
		return StandaloneRef(p.ID)
	}
	return PostRef(p.ID)
}

// SuggestedStandaloneCampaign is a standalone post's default campaign:
// posts- plus the Pacific year and month of now.
func SuggestedStandaloneCampaign(now time.Time) string {
	return "posts-" + outreach.PacificDate(now)[:7]
}

// NormalizeLinkURL trims raw and checks it is an absolute http or https URL
// with a host, at most 2048 characters, without whitespace or control
// characters.
func NormalizeLinkURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxLinkURL {
		return "", ErrBadLinkURL
	}
	for _, r := range raw {
		if r <= ' ' || r == 0x7f || unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", ErrBadLinkURL
		}
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", ErrBadLinkURL
	}
	if !strings.HasPrefix(raw, u.Scheme+"://") {
		return "", ErrBadLinkURL
	}
	return raw, nil
}

// StandaloneDestinationURL is where a tracked standalone post's short link
// points: linkURL with the four UTM tags set (overwriting any already
// there), utm_content=sp{id} keeping it unique per post.
func StandaloneDestinationURL(linkURL string, ch outreach.Channel, id int64) string {
	u, err := url.Parse(linkURL)
	if err != nil {
		return linkURL
	}
	q := u.Query()
	q.Set("utm_source", ch.UTMSource)
	q.Set("utm_medium", "social")
	q.Set("utm_campaign", "posts")
	q.Set("utm_content", StandaloneRef(id))
	u.RawQuery = q.Encode()
	return u.String()
}

// StandaloneBody is a standalone post's text as stored. Tracked: the link
// token is kept (appended after a blank line when absent) for SetLink to
// fill. Untracked: every token becomes linkURL, appended when the body does
// not then hold it. No link: a token is ErrTokenWithoutLink.
func StandaloneBody(body, linkURL string, tracked bool) (string, error) {
	if strings.TrimSpace(body) == "" {
		return "", &BodyError{Err: errors.New("post text is empty")}
	}
	switch {
	case linkURL == "":
		if strings.Contains(body, outreach.LinkToken) {
			return "", ErrTokenWithoutLink
		}
		return body, nil
	case tracked:
		if !strings.Contains(body, outreach.LinkToken) {
			body = strings.TrimRight(body, "\n") + "\n\n" + outreach.LinkToken
		}
		return body, nil
	default:
		body = strings.ReplaceAll(body, outreach.LinkToken, linkURL)
		if !strings.Contains(body, linkURL) {
			body = strings.TrimRight(body, "\n") + "\n\n" + linkURL
		}
		return body, nil
	}
}

// ValidateStandalone checks a standalone post's stored body: tracked as a
// draft (token measured as a short link), otherwise as sent.
func ValidateStandalone(ch outreach.Channel, body string, tracked bool) error {
	if tracked {
		return ValidateDraft(ch, body)
	}
	return outreach.ValidateForSend(ch, body)
}

// maxTitleRunes bounds StandaloneTitle.
const maxTitleRunes = 60

// StandaloneTitle names a standalone post in lists and reports: its first
// non-empty line, cut to 60 runes plus an ellipsis.
func StandaloneTitle(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if r := []rune(line); len(r) > maxTitleRunes {
			return string(r[:maxTitleRunes]) + "…"
		}
		return line
	}
	return ""
}

// containsURL reports whether text holds u followed by end of text or a byte
// that cannot continue a short-link key, so a longer key starting with u
// does not count.
func containsURL(text, u string) bool {
	if u == "" {
		return false
	}
	for i := 0; ; {
		j := strings.Index(text[i:], u)
		if j < 0 {
			return false
		}
		end := i + j + len(u)
		if end == len(text) || !keyByte(text[end]) {
			return true
		}
		i += j + 1
	}
}

func keyByte(b byte) bool {
	return b == '_' || b == '-' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// Post is one guide_posts row: a guide post or, since #0738, a standalone
// post (Kind).
type Post struct {
	ID                int64      `json:"id"`
	GuideSlug         string     `json:"guide_slug"`
	Channel           string     `json:"channel"`
	Body              string     `json:"body"`
	Kind              string     `json:"kind"`
	LinkURL           *string    `json:"link_url"`
	Tracked           bool       `json:"tracked"`
	DestinationURL    *string    `json:"destination_url"`
	CampaignSlug      string     `json:"campaign_slug"`
	ShortLinkKey      *string    `json:"short_link_key"`
	ShortURL          *string    `json:"short_url"`
	Status            string     `json:"status"`
	ScheduledAt       *time.Time `json:"scheduled_at"`
	PostedAt          *time.Time `json:"posted_at"`
	RemoteID          *string    `json:"remote_id"`
	RemoteURL         *string    `json:"remote_url"`
	LastError         *string    `json:"last_error"`
	AttemptGeneration int        `json:"attempt_generation"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         *time.Time `json:"updated_at"`
	// FeedHidden keeps the post off the website's posts feed (#0750).
	FeedHidden bool `json:"feed_hidden"`
	// ImagePath and ImageAlt are a standalone post's uploaded image and its
	// alt text (#0780); nil on a guide post.
	ImagePath *string `json:"image_path"`
	ImageAlt  *string `json:"image_alt"`
}

// NormalizeCampaignSlug returns slug, or CampaignSlug when it is blank, and
// ErrBadCampaignSlug when it is not ShortLinks-slug-safe.
func NormalizeCampaignSlug(slug string) (string, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return CampaignSlug, nil
	}
	if len(slug) > 100 || !campaignSlugPattern.MatchString(slug) {
		return "", ErrBadCampaignSlug
	}
	return slug, nil
}

// DestinationURL is where post id's short link points: the guide's page with
// UTM tags, utm_content=gp{id} making it unique per post. ShortLinks
// de-duplicates links on destination, so uniqueness here is what gives every
// post its own link and makes a retried mint return the same one.
func DestinationURL(base, slug string, ch outreach.Channel, id int64) string {
	q := url.Values{
		"utm_source":   {ch.UTMSource},
		"utm_medium":   {"social"},
		"utm_campaign": {"guides"},
		"utm_content":  {PostRef(id)},
	}
	return strings.TrimRight(base, "/") + "/guides/" + slug + "?" + q.Encode()
}

// DefaultBody is a new draft's text: the guide's post copy, then the link.
func DefaultBody(g guides.Guide) string {
	return g.Post + "\n\n" + outreach.LinkToken
}

// ValidateDraft checks body as it would be sent, measuring the link token as
// a short URL.
func ValidateDraft(ch outreach.Channel, body string) error {
	return outreach.ValidateForSend(ch, strings.ReplaceAll(body, outreach.LinkToken, sampleShortURL))
}

// MastodonIdempotencyKey is the Idempotency-Key for post id's attempt
// generation. Its prefix differs from Outreach's, so the two never collide.
func MastodonIdempotencyKey(id int64, generation int) string {
	k := "opencircuitsf-guide-post-" + strconv.FormatInt(id, 10)
	if generation > 0 {
		k += "-g" + strconv.Itoa(generation)
	}
	return k
}

// topic finds a postable guide: a topic guide, never a workshop guide.
func topic(slug string) (guides.Guide, bool) {
	g, ok := guides.Lookup(slug)
	return g, ok && g.Kind == guides.Topic
}

// automaticChannel resolves a channel the site posts to itself.
func automaticChannel(name string) (outreach.Channel, bool) {
	ch, ok := outreach.ChannelByName(name)
	return ch, ok && ch.Automatic
}
