// Package discord is a small plain-net/http client for posting a message to
// one Discord channel through a channel webhook (#0739).
//
// A nil *Client means "Discord not configured". The webhook URL embeds its
// token in the path, so the URL never appears in an error or a log line:
// transport errors are unwrapped from *url.Error (whose text carries the
// request URL) and API errors are built from the status and Discord's own
// message only, with the token redacted defensively.
package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

const (
	// DefaultTimeout bounds each call end to end.
	DefaultTimeout = 15 * time.Second
	// MaxContent is Discord's message content limit, counted by Length.
	MaxContent = 2000

	maxInlineRetryAfter = 5 * time.Second
	maxResponseBytes    = 1 << 20
	maxMessageRunes     = 200
	userAgent           = "OpenCircuitSF (+https://www.opencircuitsf.com)"
)

var (
	// ErrAuth is a 401/403: the webhook token was rejected. Permanent.
	ErrAuth = errors.New("discord: authentication failed")
	// ErrNotFound is a 404: the webhook (or message) does not exist. Permanent.
	ErrNotFound = errors.New("discord: not found")
	// ErrInvalid is any other 4xx, such as a rejected body. Permanent.
	ErrInvalid = errors.New("discord: invalid request")
	// ErrRateLimited is a 429. Transient.
	ErrRateLimited = errors.New("discord: rate limited")
	// ErrServer is a 5xx. Transient.
	ErrServer = errors.New("discord: server error")

	errNotWebhook = errors.New("discord: not a Discord webhook URL")
)

// APIError is a non-2xx response. It never contains the webhook URL or token.
type APIError struct {
	Status int
	// Code is Discord's JSON error code, when it sent one.
	Code    int
	Message string
	// Permanent is true when retrying cannot succeed.
	Permanent bool
	// RetryAfter is Discord's requested wait on a 429.
	RetryAfter time.Duration
	kind       error
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("discord: HTTP %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("discord: HTTP %d", e.Status)
}

// Unwrap lets errors.Is match the sentinel kind.
func (e *APIError) Unwrap() error { return e.kind }

// IsPermanent reports whether err is a client error retrying cannot fix.
// Network failures and anything not an *APIError are transient.
func IsPermanent(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Permanent
}

var (
	digitsRE   = regexp.MustCompile(`^[0-9]+$`)
	tokenRE    = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	apiPathRE  = regexp.MustCompile(`^/api(/v[0-9]+)?$`)
	discordHst = map[string]bool{"discord.com": true, "discordapp.com": true, "ptb.discord.com": true, "canary.discord.com": true}
)

// ParseWebhookURL validates a channel webhook URL and returns it with any
// trailing slash removed, plus its id and token. Discord's own hosts must be
// https under /api/webhooks or /api/vN/webhooks. Loopback hosts (tests and
// cmd/devmocks) may be http with any path prefix, but only when allowLoopback
// is true, which the server passes only when BASE_URL is localhost (#0740).
// The error never quotes the input.
func ParseWebhookURL(raw string, allowLoopback bool) (base *url.URL, id, token string, err error) {
	raw = strings.TrimSpace(raw)
	u, perr := url.Parse(raw)
	if perr != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return nil, "", "", errNotWebhook
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	parts := strings.Split(u.Path, "/")
	if len(parts) < 4 || parts[len(parts)-3] != "webhooks" {
		return nil, "", "", errNotWebhook
	}
	id, token = parts[len(parts)-2], parts[len(parts)-1]
	if !digitsRE.MatchString(id) || !tokenRE.MatchString(token) {
		return nil, "", "", errNotWebhook
	}
	prefix := strings.Join(parts[:len(parts)-3], "/")
	host := strings.ToLower(u.Hostname())
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	switch {
	case allowLoopback && local && (u.Scheme == "http" || u.Scheme == "https"):
	case u.Scheme == "https" && discordHst[host] && u.Port() == "" && apiPathRE.MatchString(prefix):
	default:
		return nil, "", "", errNotWebhook
	}
	return u, id, token, nil
}

// Client posts to one webhook.
type Client struct {
	base  *url.URL
	token string
	http  *http.Client
	// sleep waits d or until ctx ends; tests stub it.
	sleep func(ctx context.Context, d time.Duration) error

	mu      sync.Mutex
	guildID string
}

// New returns a client, or nil when webhookURL is blank; allowLoopback is
// passed to ParseWebhookURL.
func New(webhookURL string, allowLoopback bool) (*Client, error) {
	if strings.TrimSpace(webhookURL) == "" {
		return nil, nil
	}
	u, _, token, err := ParseWebhookURL(webhookURL, allowLoopback)
	if err != nil {
		return nil, err
	}
	return &Client{base: u, token: token, http: &http.Client{Timeout: DefaultTimeout}, sleep: sleepCtx}, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Enabled reports whether the client is usable; safe on a nil receiver.
func (c *Client) Enabled() bool { return c != nil }

// Length counts the way this site enforces Discord's limit: UTF-16 code
// units, URLs at their real length.
func Length(s string) int { return len(utf16.Encode([]rune(s))) }

// Message is the part of a created message this site records.
type Message struct{ ID, ChannelID, URL string }

// Webhook is the webhook object Discord returns for GET <webhook>.
type Webhook struct{ ID, Name, ChannelID, GuildID string }

func notConfigured() error {
	return &APIError{Message: "client not configured", Permanent: true, kind: ErrAuth}
}

// Execute posts content as a new message (POST <webhook>?wait=true) with all
// mention parsing disabled, so "@everyone" in a body pings no one. A webhook
// has no idempotency key: a retry after an unknown outcome may duplicate
// (#0739 decision 6). A short 429 is waited out and retried once.
func (c *Client) Execute(ctx context.Context, content string) (Message, error) {
	if c == nil {
		return Message{}, notConfigured()
	}
	if strings.TrimSpace(content) == "" {
		return Message{}, &APIError{Message: "message content is empty", Permanent: true, kind: ErrInvalid}
	}
	payload, err := json.Marshal(map[string]any{
		"content":          content,
		"allowed_mentions": map[string]any{"parse": []string{}},
	})
	if err != nil {
		return Message{}, fmt.Errorf("discord: encode request: %w", err)
	}
	u := *c.base
	u.RawQuery = "wait=true"
	var status int
	var body []byte
	for attempt := 0; ; attempt++ {
		status, body, err = c.do(ctx, http.MethodPost, u.String(), payload)
		if err != nil {
			return Message{}, err
		}
		if status >= 200 && status < 300 {
			break
		}
		ae := c.apiError(status, body)
		if status == http.StatusTooManyRequests && attempt == 0 && ae.RetryAfter <= maxInlineRetryAfter {
			if err := c.sleep(ctx, ae.RetryAfter); err != nil {
				return Message{}, fmt.Errorf("discord: rate limit wait: %w", err)
			}
			continue
		}
		return Message{}, ae
	}
	var out struct {
		ID        string `json:"id"`
		ChannelID string `json:"channel_id"`
	}
	if err := json.Unmarshal(body, &out); err != nil || !digitsRE.MatchString(out.ID) {
		// It was posted; recording no id beats a retry that duplicates.
		return Message{}, nil
	}
	m := Message{ID: out.ID, ChannelID: out.ChannelID}
	if guild := c.cachedGuild(ctx); guild != "" && digitsRE.MatchString(out.ChannelID) {
		m.URL = "https://discord.com/channels/" + guild + "/" + out.ChannelID + "/" + out.ID
	}
	return m, nil
}

func (c *Client) cachedGuild(ctx context.Context) string {
	c.mu.Lock()
	g := c.guildID
	c.mu.Unlock()
	if g != "" {
		return g
	}
	w, err := c.Info(ctx)
	if err != nil || !digitsRE.MatchString(w.GuildID) {
		return ""
	}
	return w.GuildID
}

// Info fetches the webhook object (GET <webhook>) and caches its guild id.
func (c *Client) Info(ctx context.Context) (Webhook, error) {
	if c == nil {
		return Webhook{}, notConfigured()
	}
	status, body, err := c.do(ctx, http.MethodGet, c.base.String(), nil)
	if err != nil {
		return Webhook{}, err
	}
	if status < 200 || status >= 300 {
		return Webhook{}, c.apiError(status, body)
	}
	var out struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ChannelID string `json:"channel_id"`
		GuildID   string `json:"guild_id"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return Webhook{}, &APIError{Status: status, Message: "malformed response", kind: ErrServer}
	}
	if out.GuildID != "" {
		c.mu.Lock()
		c.guildID = out.GuildID
		c.mu.Unlock()
	}
	return Webhook{ID: out.ID, Name: out.Name, ChannelID: out.ChannelID, GuildID: out.GuildID}, nil
}

// DeleteMessage removes a message the webhook posted. A message that is
// already gone (404) counts as success, reported as existed=false, as for
// the other channels.
func (c *Client) DeleteMessage(ctx context.Context, id string) (existed bool, err error) {
	if c == nil {
		return false, notConfigured()
	}
	id = strings.TrimSpace(id)
	if !digitsRE.MatchString(id) {
		return false, &APIError{Message: "missing or malformed message id", Permanent: true, kind: ErrInvalid}
	}
	u := *c.base
	u.Path += "/messages/" + id
	status, body, err := c.do(ctx, http.MethodDelete, u.String(), nil)
	if err != nil {
		return false, err
	}
	switch {
	case status >= 200 && status < 300:
		return true, nil
	case status == http.StatusNotFound:
		return false, nil
	}
	return false, c.apiError(status, body)
}

// do sends one request. Transport errors are unwrapped from *url.Error so
// the webhook URL never reaches an error string.
func (c *Client) do(ctx context.Context, method, u string, payload []byte) (int, []byte, error) {
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return 0, nil, errors.New("discord: build request failed")
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, nil, fmt.Errorf("discord: request failed: %w", c.redactErr(err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return 0, nil, errors.New("discord: read response failed")
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		b = withRetryAfter(resp, b)
	}
	return resp.StatusCode, b, nil
}

// withRetryAfter folds a Retry-After header into the body when the JSON has
// no retry_after, so apiError reads one source.
func withRetryAfter(resp *http.Response, b []byte) []byte {
	var probe struct {
		RetryAfter *float64 `json:"retry_after"`
	}
	if json.Unmarshal(b, &probe) == nil && probe.RetryAfter != nil {
		return b
	}
	if h := resp.Header.Get("Retry-After"); h != "" {
		if f, err := strconv.ParseFloat(h, 64); err == nil {
			var m map[string]any
			if json.Unmarshal(b, &m) != nil || m == nil {
				m = map[string]any{}
			}
			m["retry_after"] = f
			if nb, err := json.Marshal(m); err == nil {
				return nb
			}
		}
	}
	return b
}

// redactErr guards against an inner error that quotes the token anyway.
func (c *Client) redactErr(err error) error {
	if err == nil || c.token == "" || !strings.Contains(err.Error(), c.token) {
		return err
	}
	return redacted{err: err, msg: c.redact(err.Error())}
}

type redacted struct {
	err error
	msg string
}

func (r redacted) Error() string { return r.msg }
func (r redacted) Unwrap() error { return r.err }

func (c *Client) redact(s string) string {
	if c.token != "" {
		s = strings.ReplaceAll(s, c.token, "[redacted]")
	}
	return s
}

func (c *Client) apiError(status int, body []byte) *APIError {
	var eb struct {
		Message    string   `json:"message"`
		Code       int      `json:"code"`
		RetryAfter *float64 `json:"retry_after"`
	}
	_ = json.Unmarshal(body, &eb)
	msg := eb.Message
	if r := []rune(msg); len(r) > maxMessageRunes {
		msg = string(r[:maxMessageRunes])
	}
	e := &APIError{Status: status, Code: eb.Code, Message: c.redact(msg)}
	switch {
	case status == http.StatusTooManyRequests:
		e.kind = ErrRateLimited
		if eb.RetryAfter != nil && *eb.RetryAfter >= 0 {
			e.RetryAfter = time.Duration(*eb.RetryAfter * float64(time.Second))
		}
	case status >= 500:
		e.kind = ErrServer
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		e.kind, e.Permanent = ErrAuth, true
	case status == http.StatusNotFound:
		e.kind, e.Permanent = ErrNotFound, true
	default:
		e.kind, e.Permanent = ErrInvalid, true
	}
	return e
}
