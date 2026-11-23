package outreach

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/bluesky"
	"github.com/brennanMKE/OpenCircuitSF/internal/discord"
	"github.com/brennanMKE/OpenCircuitSF/internal/mastodon"
	"github.com/brennanMKE/OpenCircuitSF/internal/outbox"
)

const (
	defaultPollInterval = 15 * time.Second
	// sendBudget bounds one post end to end (login, existence check,
	// thumbnail upload, create).
	sendBudget = 60 * time.Second
	// mediaBudget bounds a Mastodon image upload, processing poll included
	// (#0572); it sits inside sendBudget and leaves room for the post itself.
	mediaBudget = 25 * time.Second
	// writeBudget bounds the status writes after a send. It is independent of
	// the send context, which may be spent by then.
	writeBudget = 10 * time.Second
	// orphanStaleAfter is how long a claimed row may sit in sending before the
	// sweep returns it to the queue: comfortably above one send budget.
	orphanStaleAfter = 5 * time.Minute
	promoteBatch     = 10
	claimBatch       = 5

	settingQueueMaxRetries = "queue_max_retries"
)

// publisherKinds scopes every claim, sweep and select to this publisher's
// own kind, so it never touches an email row and the mail worker never
// touches a post.
var publisherKinds = []outbox.Kind{outbox.KindOutreachPost}

// Settings reads a settings row.
type Settings interface {
	GetSetting(ctx context.Context, key string) (string, error)
}

// ClientSource yields the current Bluesky, Mastodon and Discord clients; any
// may be nil. Admin Settings can replace a client at runtime (#0564), so consumers
// ask the source each time instead of holding a client from boot.
type ClientSource interface {
	Bluesky() *bluesky.Client
	Mastodon() *mastodon.Client
	Discord() *discord.Client
}

// staticClients is a ClientSource over fixed clients.
type staticClients struct {
	bs *bluesky.Client
	ma *mastodon.Client
	dc *discord.Client
}

func (s staticClients) Bluesky() *bluesky.Client   { return s.bs }
func (s staticClients) Mastodon() *mastodon.Client { return s.ma }
func (s staticClients) Discord() *discord.Client   { return s.dc }

// Clients is one capture of a ClientSource: a Settings save in the middle of
// a send must not hand a nil client to the post.
type Clients struct {
	Bluesky  *bluesky.Client
	Mastodon *mastodon.Client
	Discord  *discord.Client
}

// CaptureClients reads every client from src once; a nil src is the zero
// value (nothing configured).
func CaptureClients(src ClientSource) Clients {
	if src == nil {
		return Clients{}
	}
	return Clients{Bluesky: src.Bluesky(), Mastodon: src.Mastodon(), Discord: src.Discord()}
}

// Enabled reports whether the named automatic channel has a client.
func (c Clients) Enabled(name string) bool {
	switch name {
	case "bluesky":
		return c.Bluesky.Enabled()
	case "mastodon":
		return c.Mastodon.Enabled()
	case "discord":
		return c.Discord.Enabled()
	}
	return false
}

// PublisherDeps are the Publisher's collaborators. A nil Bluesky, Mastodon or
// Discord client means that channel is not configured. Clients, when set,
// supersedes the fixed clients so the connection can change at runtime.
type PublisherDeps struct {
	Store    *Store
	Outbox   *outbox.Store
	Settings Settings
	Bluesky  *bluesky.Client
	Mastodon *mastodon.Client
	Discord  *discord.Client
	Clients  ClientSource
	// MediaDir is where /media/ cover images live on disk; empty disables
	// thumbnails.
	MediaDir string
	// MediaDirFn, when set, is read on every thumbnail instead of MediaDir,
	// so a directory saved in Settings takes effect without a restart.
	MediaDirFn   func() string
	PollInterval time.Duration // default 15s
	// CardURLFn reports which URL the Bluesky card points at, "short" (the
	// tracked link, default) or "canonical" (the workshop's own URL with UTM),
	// read on every send so a Settings save applies at once (#0571).
	CardURLFn func() string
	// SiteBaseURL builds the canonical card URL; empty falls back to the
	// short link.
	SiteBaseURL string
	// Tracker, when set, is started and stopped with the publisher (#0547), so
	// the process wires one background type and one shutdown budget.
	Tracker *Tracker
	// Companion, when set, is another background publisher (#0658: the
	// guide-post publisher) started and stopped with this one, as Tracker
	// is, so the process still wires one background type and one shutdown
	// budget.
	Companion Companion
	Log       *slog.Logger
	// OnPosted is called after a send is recorded as posted, so the posts
	// feed's caches can be cleared (#0745); nil does nothing.
	OnPosted func()
}

// Companion is a background loop run beside the Publisher.
type Companion interface {
	Run(ctx context.Context)
	Stop(ctx context.Context) error
}

// Publisher promotes due scheduled posts onto the outbound queue and posts
// claimed rows to Bluesky and Mastodon. Run it in one goroutine; Stop it.
type Publisher struct {
	store    *Store
	outbox   *outbox.Store
	settings Settings
	clients  ClientSource
	mediaDir func() string
	cardURL  func() string
	siteBase string
	poll     time.Duration
	log      *slog.Logger
	tracker  *Tracker
	onPosted func()
	comp     Companion
	thumbs   thumbCache

	stopCh   chan struct{}
	doneCh   chan struct{}
	stopOnce sync.Once
	runMu    sync.Mutex
	running  bool
}

// NewPublisher builds a Publisher. It starts nothing.
func NewPublisher(d PublisherDeps) *Publisher {
	if d.PollInterval <= 0 {
		d.PollInterval = defaultPollInterval
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Clients == nil {
		d.Clients = staticClients{d.Bluesky, d.Mastodon, d.Discord}
	}
	mediaDirFn := d.MediaDirFn
	if mediaDirFn == nil {
		dir := d.MediaDir
		mediaDirFn = func() string { return dir }
	}
	return &Publisher{
		store: d.Store, outbox: d.Outbox, settings: d.Settings, clients: d.Clients,
		mediaDir: mediaDirFn, cardURL: d.CardURLFn, siteBase: d.SiteBaseURL, poll: d.PollInterval, log: d.Log, tracker: d.Tracker, comp: d.Companion, onPosted: d.OnPosted,
		stopCh: make(chan struct{}), doneCh: make(chan struct{}),
	}
}

// ChannelConfigured reports whether the named automatic channel has a working
// client. Safe on a nil receiver; false for manual channels.
func (p *Publisher) ChannelConfigured(name string) bool {
	if p == nil {
		return false
	}
	return CaptureClients(p.clients).Enabled(name)
}

// Run blocks, passing every poll interval, until Stop is called or ctx is
// done.
func (p *Publisher) Run(ctx context.Context) {
	p.runMu.Lock()
	p.running = true
	p.runMu.Unlock()
	defer close(p.doneCh)
	if p.tracker != nil {
		go p.tracker.Run(ctx)
	}
	if p.comp != nil {
		go p.comp.Run(ctx)
	}
	for {
		select {
		case <-p.stopCh:
			return
		case <-ctx.Done():
			return
		default:
		}
		worked, err := p.pass(ctx)
		if err != nil {
			p.log.Error("outreach: publisher pass failed", "err", err)
		}
		if worked {
			continue
		}
		select {
		case <-p.stopCh:
			return
		case <-ctx.Done():
			return
		case <-time.After(p.poll):
		}
	}
}

// Stop tells Run to finish its current row and return, and waits for it or
// for ctx. It claims and releases nothing itself: a row mid-send when ctx
// expires is left sending and returned to the queue by the next orphan sweep.
// Safe to call more than once, and safe when Run was never started.
//
// A tracker given in the deps is stopped within the same ctx, first, then
// the companion: it
// cancels its own in-flight request, so it returns promptly and a slow remote
// answer cannot eat the publisher's share of the budget. The first error is
// returned.
func (p *Publisher) Stop(ctx context.Context) error {
	p.stopOnce.Do(func() { close(p.stopCh) })
	var terr error
	if p.tracker != nil {
		terr = p.tracker.Stop(ctx)
	}
	if p.comp != nil {
		if cerr := p.comp.Stop(ctx); cerr != nil && terr == nil {
			terr = cerr
		}
	}
	p.runMu.Lock()
	running := p.running
	p.runMu.Unlock()
	if !running {
		return terr
	}
	select {
	case <-p.doneCh:
		return terr
	case <-ctx.Done():
		if terr != nil {
			return terr
		}
		return ctx.Err()
	}
}

// pass is one sweep, promote, claim and send cycle. worked reports whether it
// claimed anything, so Run loops again without sleeping.
func (p *Publisher) pass(ctx context.Context) (worked bool, err error) {
	if _, err := p.outbox.OrphanSweep(ctx, orphanStaleAfter, publisherKinds); err != nil {
		return false, fmt.Errorf("orphan sweep: %w", err)
	}
	promoted, held, err := p.store.PromoteDue(ctx, promoteBatch)
	if err != nil {
		return false, fmt.Errorf("promote due: %w", err)
	}
	if held > 0 {
		p.log.Warn("outreach: scheduled posts held because their workshop is not published", "held", held)
	}
	if promoted > 0 {
		p.log.Info("outreach: scheduled posts queued", "count", promoted)
	}
	ids, err := p.outbox.SelectDue(ctx, claimBatch, publisherKinds)
	if err != nil {
		return false, fmt.Errorf("select due: %w", err)
	}
	for _, id := range ids {
		select {
		case <-p.stopCh:
			return worked, nil
		case <-ctx.Done():
			return worked, nil
		default:
		}
		row, claimed, err := p.outbox.ClaimRow(ctx, id)
		if err != nil {
			p.log.Warn("outreach: claim failed", "id", id, "err", err)
			continue
		}
		if !claimed {
			p.log.Warn("outreach: due row was claimed elsewhere", "id", id)
			continue
		}
		worked = true
		p.sendOne(ctx, row)
	}
	return worked, nil
}

type postPayload struct {
	PostID int64 `json:"post_id"`
}

func (p *Publisher) sendOne(parent context.Context, row outbox.Row) {
	ctx, cancel := context.WithTimeout(parent, sendBudget)
	defer cancel()

	var pl postPayload
	if err := json.Unmarshal(row.Payload, &pl); err != nil || pl.PostID <= 0 {
		p.log.Warn("outreach: undecodable payload, abandoning row", "id", row.ID)
		p.settle(row, "bad payload", 0)
		return
	}
	job, err := p.store.LoadForSend(ctx, pl.PostID)
	if errors.Is(err, ErrNotFound) {
		p.log.Warn("outreach: post is gone, closing row", "id", row.ID, "post_id", pl.PostID)
		p.markDone(row)
		return
	}
	if err != nil {
		p.log.Warn("outreach: could not load post", "id", row.ID, "post_id", pl.PostID, "err", err)
		p.settle(row, "could not load the post; retrying", p.maxRetries())
		return
	}
	if job.Status != "queued" {
		p.log.Warn("outreach: post is no longer queued, closing row", "id", row.ID, "post_id", job.ID, "status", job.Status)
		p.markDone(row)
		return
	}
	if job.WorkshopStatus != "published" {
		p.hold(row, job)
		return
	}
	// Captured once: a Settings save in the middle of a send must not hand a
	// nil client to Post.
	cl := CaptureClients(p.clients)
	bs, ma := cl.Bluesky, cl.Mastodon
	ch, ok := ChannelByName(job.Channel)
	if !ok || !cl.Enabled(ch.Name) {
		p.fail(row, job, label(ch, job.Channel)+" is not configured on this server", true)
		return
	}
	if err := ValidateForSend(ch, job.Body); err != nil {
		p.fail(row, job, "Cannot post: "+err.Error(), true)
		return
	}
	if job.ShortURL == nil {
		p.fail(row, job, "Cannot post: the post has no short link", true)
		return
	}

	var remoteID, remoteURL, notice string
	switch ch.Name {
	case "bluesky":
		res, err := p.postBluesky(ctx, bs, job)
		if err != nil {
			p.postFailed(row, job, ch, err, bluesky.IsPermanent(err))
			return
		}
		remoteID, remoteURL = res.URI, res.WebURL
		if res.ThumbErr != nil {
			p.log.Warn("outreach: thumbnail upload failed, posted without it", "post_id", job.ID, "err", res.ThumbErr)
		}
	case "mastodon":
		var st mastodon.Status
		var adopted bool
		st, adopted, notice, err = p.postMastodon(ctx, ma, row, job)
		if err != nil {
			p.postFailed(row, job, ch, err, mastodon.IsPermanent(err))
			return
		}
		remoteID, remoteURL = st.ID, st.URL
		if adopted {
			p.log.Info("outreach: adopted an existing Mastodon status instead of posting again", "post_id", job.ID)
		}
	case "discord":
		// A webhook has no idempotency key and cannot list its messages, so
		// a retry after an unknown outcome may post a duplicate (#0739
		// decision 6); the operator deletes it in Discord.
		m, err := cl.Discord.Execute(ctx, job.Body)
		if err != nil {
			p.postFailed(row, job, ch, err, discord.IsPermanent(err))
			return
		}
		remoteID, remoteURL = m.ID, m.URL
	}

	wctx, wcancel := context.WithTimeout(context.WithoutCancel(parent), writeBudget)
	defer wcancel()
	ok, err = p.store.MarkRemotePosted(wctx, job.ID, remoteID, remoteURL, notice, time.Now())
	switch {
	case err != nil:
		// The post exists remotely; the retry finds it (Bluesky getRecord,
		// Mastodon idempotency key) and records it without a duplicate.
		p.log.Error("outreach: posted but could not record it", "post_id", job.ID, "err", err)
		p.settle(row, "posted, but recording it failed; retrying", p.maxRetries())
		return
	case !ok:
		p.log.Warn("outreach: posted but the post was no longer queued", "post_id", job.ID)
	default:
		if p.onPosted != nil {
			p.onPosted()
		}
	}
	p.markDone(row)
}

// priorAttemptUnknown reports whether an earlier attempt for this post may
// have succeeded without the site hearing of it: this row has been claimed
// before (a transient failure, since a permanent one abandons the row), or an
// earlier row for the same post was claimed, as after a manual Retry. Any
// earlier claim counts, even a permanent-classified one, since a permanent
// classification can be wrong after a write that did happen. The history
// comes from outbound_queue, because a Retry clears the post's own last_error.
func (p *Publisher) priorAttemptUnknown(ctx context.Context, row outbox.Row) (bool, error) {
	if row.Attempts > 1 {
		return true, nil
	}
	return p.outbox.HasPriorAttempt(ctx, row.Kind, row.Recipient, row.ID)
}

// postMastodon posts the status, or on an attempt after one of unknown
// outcome first looks for a recent status of ours carrying the post's short
// link and adopts it (#0553). The instance forgets an Idempotency-Key after
// about an hour, so the key alone cannot make a late retry safe. If the look
// fails, the error is returned and the row retries rather than posting blind.
// A fresh post attaches the cover when it has alt text (#0572); notice says
// why it went out without one, for the card.
func (p *Publisher) postMastodon(ctx context.Context, masto *mastodon.Client, row outbox.Row, job SendJob) (st mastodon.Status, adopted bool, notice string, err error) {
	prior, perr := p.priorAttemptUnknown(ctx, row)
	if perr != nil {
		return mastodon.Status{}, false, "", perr
	}
	if prior && job.ShortURL != nil {
		found, ok, ferr := masto.FindRecentStatusWithURL(ctx, *job.ShortURL)
		if ferr != nil {
			return mastodon.Status{}, false, "", ferr
		}
		if ok {
			return found, true, "", nil
		}
	}
	ids, notice := p.mastodonMedia(ctx, masto, job)
	st, err = masto.PostStatus(ctx, job.Body, MastodonIdempotencyKey(job.ID, job.AttemptGeneration), ids...)
	return st, false, notice, err
}

// MastodonNoticeNoAlt and MastodonNoticeUploadFailed are the card notices for
// a Mastodon post that went out as text only although the event has a cover
// (#0572).
const (
	MastodonNoticeNoAlt        = "Posted without image: no alt text. Add an image description under the event's cover so the picture goes out next time."
	MastodonNoticeUploadFailed = "Posted without image: the upload to Mastodon failed."
)

// mastodonMedia uploads the cover for a Mastodon post: the same bytes as the
// Bluesky thumbnail, and only with alt text (#0572). No cover means no media
// and no notice; otherwise a text-only post carries a notice saying why.
func (p *Publisher) mastodonMedia(ctx context.Context, masto *mastodon.Client, job SendJob) ([]string, string) {
	if job.CoverImage == nil || strings.TrimSpace(*job.CoverImage) == "" {
		return nil, ""
	}
	if job.CoverAlt == nil || strings.TrimSpace(*job.CoverAlt) == "" {
		return nil, MastodonNoticeNoAlt
	}
	data, mime, reason := p.thumbnail(job.CoverImage)
	if data == nil {
		return nil, reason
	}
	mctx, cancel := context.WithTimeout(ctx, mediaBudget)
	defer cancel()
	id, err := masto.UploadMedia(mctx, data, mime, *job.CoverAlt)
	if err != nil {
		p.log.Warn("outreach: Mastodon image upload failed, posting without it", "post_id", job.ID, "err", err)
		return nil, MastodonNoticeUploadFailed
	}
	return []string{id}, ""
}

func label(ch Channel, name string) string {
	if ch.Label != "" {
		return ch.Label
	}
	return name
}

func (p *Publisher) postBluesky(ctx context.Context, bsky *bluesky.Client, job SendJob) (bluesky.PostResult, error) {
	cardURI := *job.ShortURL
	if p.cardURL != nil && p.cardURL() == "canonical" && p.siteBase != "" {
		if ch, ok := ChannelByName(job.Channel); ok {
			if wv, ok := WaveByName(job.Wave); ok {
				cardURI = DestinationURL(p.siteBase, Facts{Slug: job.Slug}, ch, wv)
			}
		}
	}
	in := bluesky.PostInput{
		Text:      job.Body,
		RKey:      BlueskyRKey(job.CreatedAt, job.ID, job.AttemptGeneration),
		CreatedAt: time.Now(),
		Embed: &bluesky.ExternalCard{
			URI: cardURI, Title: job.Title, Description: deref(job.Summary),
		},
	}
	in.Embed.Thumb, in.Embed.ThumbMIME, _ = p.thumbnail(job.CoverImage)
	return bsky.Post(ctx, in)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// postFailed turns a client error into a user-facing, secret-free last_error
// and settles the row.
func (p *Publisher) postFailed(row outbox.Row, job SendJob, ch Channel, err error, permanent bool) {
	p.log.Warn("outreach: post attempt failed", "post_id", job.ID, "channel", ch.Name, "attempt", row.Attempts, "permanent", permanent, "err", err)
	if permanent {
		p.fail(row, job, ch.Label+" rejected the post: "+briefError(err), true)
		return
	}
	max := p.maxRetries()
	if row.Attempts >= max {
		p.fail(row, job, fmt.Sprintf("%s is unreachable or failing (attempt %d of %d); giving up: %s", ch.Label, row.Attempts, max, briefError(err)), false)
		return
	}
	p.fail(row, job, fmt.Sprintf("%s is unreachable or failing (attempt %d of %d); retrying: %s", ch.Label, row.Attempts, max, briefError(err)), false)
}

// briefError is the client error text, which is already secret-free (each
// client redacts its credentials), bounded in length.
func briefError(err error) string {
	s := err.Error()
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "..."
	}
	return s
}

// fail records msg on the post and settles the outbox row: permanent goes
// straight to abandoned and failed; otherwise the standard backoff applies
// until the retry budget is spent.
func (p *Publisher) fail(row outbox.Row, job SendJob, msg string, permanent bool) {
	max := 0
	if !permanent {
		max = p.maxRetries()
	}
	final := permanent || row.Attempts >= max
	ctx, cancel := context.WithTimeout(context.Background(), writeBudget)
	defer cancel()
	if _, err := p.outbox.MarkRetryOrAbandon(ctx, row.ID, row.Attempts, msg, max); err != nil {
		p.log.Error("outreach: could not settle queue row", "id", row.ID, "err", err)
	}
	if _, err := p.store.MarkSendError(ctx, job.ID, msg, final); err != nil {
		p.log.Error("outreach: could not record send error", "post_id", job.ID, "err", err)
	}
}

// settle settles a row that has no loadable post to record an error on.
func (p *Publisher) settle(row outbox.Row, msg string, max int) {
	ctx, cancel := context.WithTimeout(context.Background(), writeBudget)
	defer cancel()
	if _, err := p.outbox.MarkRetryOrAbandon(ctx, row.ID, row.Attempts, msg, max); err != nil {
		p.log.Error("outreach: could not settle queue row", "id", row.ID, "err", err)
	}
}

func (p *Publisher) markDone(row outbox.Row) {
	ctx, cancel := context.WithTimeout(context.Background(), writeBudget)
	defer cancel()
	if _, err := p.outbox.MarkDone(ctx, row.ID); err != nil {
		p.log.Error("outreach: could not close queue row", "id", row.ID, "err", err)
	}
}

// hold is the send-time re-check: the workshop was canceled or unpublished
// after the post was queued.
func (p *Publisher) hold(row outbox.Row, job SendJob) {
	ctx, cancel := context.WithTimeout(context.Background(), writeBudget)
	defer cancel()
	p.log.Warn("outreach: workshop not published, holding post", "post_id", job.ID, "workshop_status", job.WorkshopStatus)
	if _, err := p.outbox.MarkSkipped(ctx, row.ID, "event not published"); err != nil {
		p.log.Error("outreach: could not skip queue row", "id", row.ID, "err", err)
	}
	if _, err := p.store.HoldQueued(ctx, job.ID, HeldNotPublishedMessage(job.WorkshopStatus)); err != nil {
		p.log.Error("outreach: could not hold post", "post_id", job.ID, "err", err)
	}
}

// maxRetries reads settings.queue_max_retries, falling back to the outbox
// default on any read or parse failure, as the mail worker does.
func (p *Publisher) maxRetries() int {
	if p.settings == nil {
		return outbox.DefaultMaxRetries
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeBudget)
	defer cancel()
	raw, err := p.settings.GetSetting(ctx, settingQueueMaxRetries)
	if err != nil {
		p.log.Warn("outreach: settings read failed, using the default retry count", "err", err)
		return outbox.DefaultMaxRetries
	}
	n, perr := strconv.Atoi(strings.TrimSpace(raw))
	if perr != nil || n <= 0 {
		return outbox.DefaultMaxRetries
	}
	return n
}
