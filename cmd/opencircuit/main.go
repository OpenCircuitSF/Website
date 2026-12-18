package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // #0156: embed the IANA tzdata database in the binary so
	// internal/handlers' announceLocation (America/Los_Angeles,
	// admin_workshop_announce.go) can load at package init without relying
	// on the host having its own copy. A missing host tzdata is not the
	// deploy target's normal case today (Amazon Linux ships it,
	// AGENTS.md §7), but a future scratch/distroless base would otherwise
	// panic the whole binary at startup rather than just the announce
	// path — mustLoadLocation's panic-on-missing-zone behavior is correct
	// and stays; this only removes the host as a source of that failure.

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/apitokens"
	"github.com/brennanMKE/OpenCircuitSF/internal/audit"
	"github.com/brennanMKE/OpenCircuitSF/internal/auth"
	"github.com/brennanMKE/OpenCircuitSF/internal/cadence"
	"github.com/brennanMKE/OpenCircuitSF/internal/config"
	"github.com/brennanMKE/OpenCircuitSF/internal/crt"
	"github.com/brennanMKE/OpenCircuitSF/internal/db"
	"github.com/brennanMKE/OpenCircuitSF/internal/devstore"
	"github.com/brennanMKE/OpenCircuitSF/internal/events"
	"github.com/brennanMKE/OpenCircuitSF/internal/eventtypes"
	"github.com/brennanMKE/OpenCircuitSF/internal/feed"
	"github.com/brennanMKE/OpenCircuitSF/internal/guideposts"
	"github.com/brennanMKE/OpenCircuitSF/internal/handlers"
	"github.com/brennanMKE/OpenCircuitSF/internal/inbound"
	"github.com/brennanMKE/OpenCircuitSF/internal/interests"
	"github.com/brennanMKE/OpenCircuitSF/internal/luma"
	"github.com/brennanMKE/OpenCircuitSF/internal/mailing"
	"github.com/brennanMKE/OpenCircuitSF/internal/mcpserver"
	"github.com/brennanMKE/OpenCircuitSF/internal/media"
	"github.com/brennanMKE/OpenCircuitSF/internal/middleware"
	"github.com/brennanMKE/OpenCircuitSF/internal/outbox"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreachconn"
	"github.com/brennanMKE/OpenCircuitSF/internal/publicapi"
	"github.com/brennanMKE/OpenCircuitSF/internal/publicmcp"
	"github.com/brennanMKE/OpenCircuitSF/internal/seo"
	"github.com/brennanMKE/OpenCircuitSF/internal/serversettings"
	"github.com/brennanMKE/OpenCircuitSF/internal/sesnotify"
	"github.com/brennanMKE/OpenCircuitSF/internal/subscribers"
	"github.com/brennanMKE/OpenCircuitSF/internal/venues"
	"github.com/brennanMKE/OpenCircuitSF/internal/workshops"
	"github.com/brennanMKE/OpenCircuitSF/web"
)

const version = "0.28.1"

// commitHash records the git commit the running binary was built from. It is
// "unknown" unless overridden at build time via -ldflags, which is exactly
// how a cross-compiled binary is built since #0509 — production is no longer
// built from an on-box checkout, so this is the only way to ask a running
// process what source it actually contains. docs/deployment.md's redeploy
// procedure sets it:
//
//	go build -ldflags "-X main.commitHash=$(git rev-parse HEAD)" ...
var commitHash = "unknown"

// versionString formats the identity `opencircuit version`/`--version` prints
// and the value `main()`'s default branch falls back to: the semantic version
// plus the embedded commit hash, so a build produced by #0509's cross-compile
// procedure is traceable to the source it was built from without needing the
// on-box checkout that procedure deliberately no longer keeps current.
func versionString() string {
	return fmt.Sprintf("opencircuit %s (%s)", version, commitHash)
}

// buildID is the build identity the SPA compares against GET /api/version
// to notice that a newer build has been deployed (#0715).
func buildID() string { return version + "+" + commitHash }

func main() {
	// Subcommand routing: `opencircuit serve` starts the HTTP server;
	// `opencircuit seed` bootstraps the admin user; anything else (including
	// no argument, `version`, or `--version`) prints the version and commit hash.
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	switch cmd {
	case "serve":
		if err := serve(); err != nil {
			log.Fatalf("opencircuit: %v", err)
		}
	case "seed":
		if err := seed(); err != nil {
			log.Fatalf("opencircuit: %v", err)
		}
	default:
		fmt.Println(versionString())
	}
}

// serve loads configuration, connects the database pool (Postgres path) or
// constructs the in-memory dev store (dev path), mounts the routes, and listens
// on the configured port until the process is terminated.
func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// ── Backend selection ────────────────────────────────────────────────────
	// Dev mode is engaged ONLY by an explicit STORAGE=json — never by an empty
	// DATABASE_URL — so production can never silently fall back to the in-memory
	// store and lose data. Without STORAGE=json the Postgres path always runs.
	if cfg.DevMode() {
		return serveDevMode(cfg)
	}
	return servePostgres(cfg)
}

// buildSEOSite constructs the *seo.Site shared by mountAndServe's per-route
// meta-tag middleware, GET /sitemap.xml, and GET /robots.txt (#0019, #0020),
// reading the embedded, built dist/index.html (web/index.html's %%OC_*%%
// placeholder markers) once. Called from servePostgres and serveDevMode --
// not from inside mountAndServe itself -- specifically so the caller can
// also hand the identical *seo.Site to NewAdminWorkshopsHandler as its cache
// invalidator (servePostgres only; #0054, carried in from #0051's review
// Ruling 1): threading one shared instance out to both call sites is what
// makes a workshop mutation and the SEO renderer/sitemap provably read from
// the same cache, rather than leaving mountAndServe to build its own,
// second, never-invalidated Site the way it did before this issue.
// source is nil on the dev-mode path (STORAGE=json has no workshops-table
// backing -- see serveDevMode's call site). archive (#0123) is likewise nil
// on that path -- STORAGE=json has no email_campaigns-table backing either.
func buildSEOSite(cfg *config.Config, source seo.WorkshopSource, archive seo.ArchiveSource) (*seo.Site, error) {
	indexHTML, err := fs.ReadFile(web.DistFS(), "index.html")
	if err != nil {
		return nil, fmt.Errorf("buildSEOSite: read embedded index.html: %w", err)
	}
	site := seo.NewSite(indexHTML, cfg.BaseURL, source, archive)
	site.SetBuildID(buildID())
	return site, nil
}

// servePostgres is the production path: connects to Postgres, constructs the
// real stores, and serves.
func servePostgres(cfg *config.Config) error {
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Server settings (#0566): operational values saved in admin Settings, each
	// falling back to its environment variable. Restart-time fields are copied
	// into cfg here, before anything that reads them is built.
	serverSettings := serversettings.NewManager(serversettings.NewStore(pool), map[string]string{
		serversettings.KeyMediaDir:         cfg.MediaDir,
		serversettings.KeyEmailFrom:        cfg.EmailFrom,
		serversettings.KeyEmailReplyTo:     cfg.EmailReplyTo,
		serversettings.KeyEmailListDomain:  cfg.EmailListDomain,
		serversettings.KeySESSandbox:       strconv.FormatBool(cfg.SESSandbox),
		serversettings.KeySESInboundBucket: cfg.SESInboundBucket,
		serversettings.KeySendBatchSize:    strconv.Itoa(cfg.SendBatchSize),
	}, serverSettingsDefaults(cfg), media.CheckWritable, slog.Default())
	if err := serverSettings.Reload(ctx); err != nil {
		return fmt.Errorf("server settings: %w", err)
	}
	applyBootSettings(cfg, serverSettings)

	wa, err := auth.NewWebAuthn(cfg)
	if err != nil {
		return err
	}

	// MAILER_NOOP guard (carried into #0026 from #0027's review): refuse to
	// start with outbound email silently disabled anywhere but a local dev
	// box. Without this, #0026's uniform 202 makes a no-op'd mailer
	// completely invisible — the caller always sees the same success
	// response, and the operator sees no error, while every confirmation
	// and already-subscribed email simply stops arriving.
	if err := checkMailerNoOp(cfg, slog.Default()); err != nil {
		return err
	}

	// Mailer: the real SES v2 API mailer, authenticated via the EC2 instance
	// role's default AWS credential chain (#0027) — replacing the SMTP-based
	// auth.SESMailer, which could never authenticate (this project has no
	// static AWS credentials and no SES SMTP username/password in
	// configuration; see #0007). MAILER_NOOP=true swaps in a stdout no-op
	// instead, for local development against Postgres before SES domain
	// verification/DKIM/production access is done (AGENTS.md §10 item 2).
	// SEND_WORKER_ENABLED=false plus an unconfigured SES swaps in a third
	// kind, mailing.UnconfiguredMailer, that fails loudly at every Send
	// instead of either sending for real or silently no-opping (#0472) — see
	// newSESSender's own doc comment for the exact decision.
	//
	// sesSender is the shared internal/mailing.Mailer primitive, used by
	// the campaign send worker, #0046's test-send handler, and #0126's
	// OutboxWorker (which now performs every outbound send in this
	// process, including the three transactional auth emails
	// auth.SESMailer used to send directly — see that type's doc comment
	// for why it now enqueues instead).
	sesSender, err := newSESSender(ctx, cfg)
	if err != nil {
		return fmt.Errorf("opencircuit: constructing SES mailer: %w", err)
	}

	// auth.Mailer never talks to AWS directly regardless of which sesSender
	// case above fired: despite its name, auth.SESMailer only enqueues onto
	// outbound_queue (#0126) — internal/mailing.OutboxWorker performs the
	// actual send later, through sesSender. So its only distinction is
	// MAILER_NOOP; #0472's new case does not change it.
	var mailer auth.Mailer
	if cfg.MailerNoOp {
		mailer = auth.NoOpMailer{BaseURL: cfg.BaseURL}
	} else {
		mailer = auth.NewSESMailer(pool, cfg)
	}

	// Append-only audit log writer, shared by every service/handler that
	// records an action. Auth ceremonies write their entries inside their own
	// transaction (WriteTx); API/admin handlers log-and-continue (Record) since
	// their action has already committed.
	auditLogger := audit.New(pool)

	store := auth.NewStore(pool)
	regSvc := auth.NewRegistrationService(store, wa, mailer, auditLogger, cfg)
	loginSvc := auth.NewLoginService(store, wa, mailer, auditLogger, slog.Default())
	recoverSvc := auth.NewRecoveryService(store, wa, mailer, auditLogger)
	authH := handlers.NewAuthHandler(regSvc, loginSvc, recoverSvc, slog.Default())
	credsH := handlers.NewCredentialsHandler(store, auditLogger)
	settingsH := handlers.NewSettingsHandler(store, auditLogger)
	// Admin user management: list/detail/deactivate/reactivate. The
	// deactivate/reactivate paths write their account.deactivated/reactivated
	// audit row inside the store's transaction (WriteTx) so it commits
	// atomically with the active flip and session deletion.
	adminUsersH := handlers.NewAdminUsersHandler(store, auditLogger)
	// Admin audit log view: paginated, newest-first, optional ?user_id=
	// filter. Reads through audit.Reader over the same shared pool as the writer.
	adminAuditH := handlers.NewAdminAuditHandler(audit.NewReader(pool))

	// Subscribe endpoint (#0026): double opt-in signup with anti-abuse
	// controls. subscribers.Store and interests.Store are both #0025/#0023's
	// approved data layers. suppressionsStore (#0033) is the real
	// implementation of handlers.SuppressionChecker — it replaces the
	// handlers.NoSuppressions placeholder every branch used before this
	// table existed; see internal/subscribers/suppressions.go's package doc
	// comment and handlers.SuppressionChecker's doc comment.
	subscribersStore := subscribers.NewStore(pool)
	interestsStore := interests.NewStore(pool)
	suppressionsStore := subscribers.NewSuppressionStore(pool)
	// outbox.NewStore(pool) (#0254) is the same stateless wrapper every
	// other outbox.NewStore(pool) call site in this file constructs — it
	// is what makes an accepted 202 from POST /api/subscribe durably mean
	// a committed signup attempt: see internal/handlers/subscribe_intake.go's
	// package doc comment.
	subscribeH := handlers.NewSubscribeHandler(
		subscribersStore, interestsStore,
		suppressionsStore, auditLogger, cfg.BaseURL, slog.Default(),
		outbox.NewStore(pool),
	)

	// sesEventsStore (internal/sesnotify, #0038) is constructed here, ahead
	// of sesNotifyH below. #0124 retired the windowed soft-bounce count
	// (CountRecentSoftBounces/…Pool) that used to give adminSubscribersH a
	// second reason to hold this store — the admin detail view's streak now
	// reads straight off the subscribers row (subscribers.Store, already
	// wired below) with no query through sesnotify at all. sesEventsStore
	// is still constructed here, ahead of sesNotifyH, because #0124's new
	// admin deliverability screen needs it too — see adminDeliverabilityH
	// below.
	sesEventsStore := sesnotify.NewStore(pool)

	// Admin-only interest taxonomy CRUD (#0024, PRD §5.2/§6.1): reuses the
	// same interestsStore constructed just above for the subscribe endpoint —
	// interests.Store is a stateless wrapper over the shared pool, so one
	// instance safely backs both call sites.
	adminInterestsH := handlers.NewAdminInterestsHandler(interestsStore, auditLogger)

	// Admin-only event type CRUD (#0613).

	// Campaign store, constructed here (ahead of the rest of the campaign
	// wiring further below) so it can be handed to adminWorkshopsH just
	// below as well: #0056's announce-to-list shortcut and #0041's
	// hand-composed campaigns share the exact same CampaignStore.Create
	// call path over the exact same instance, never two independently
	// constructed ones.
	campaignsStore := mailing.NewCampaignStore(pool)

	// Workshop CRUD (#0051, PRD §5.2/§6.2/§8): admin create/list/edit/delete
	// plus the public read routes (#0053/#0054's index and detail pages).
	// workshopsStore is internal/workshops' data-access layer over
	// migration 000020's workshops/workshop_interests tables (#0050).
	//
	// #0054 wires the cache-invalidation seam #0051 deliberately deferred
	// (carried in from #0073's review, formerly a literal nil here): site is
	// built by buildSEOSite from the SAME workshopsStore, wrapped by
	// workshopSEOSource (workshop_seo_source.go), that this handler mutates
	// -- and the identical *seo.Site pointer is threaded into mountAndServe
	// below, so AdminWorkshopsHandler.invalidate() and the SEO
	// renderer/sitemap GET /events/{slug} and GET /sitemap.xml read from
	// are provably the same instance, not two independently-constructed
	// ones (see cmd/opencircuit/seo_wiring_test.go).
	//
	// campaignsStore (#0056) backs POST /admin/workshops/{id}/announce —
	// see internal/handlers/admin_workshop_announce.go's package doc
	// comment for why that route lives on this handler rather than its own
	// type.
	workshopsStore := workshops.NewStore(pool)
	site, err := buildSEOSite(cfg, workshopSEOSource{store: workshopsStore}, campaignArchiveSEOSource{store: campaignsStore})
	if err != nil {
		return err
	}
	// The posts feed at /feed.xml (#0749) reads the internal/feed store
	// (#0744). One instance, so #0745's public operation can reuse it.
	postsFeedStore := feed.NewStore(pool, cfg.BaseURL)
	site.SetPostsFeed(postsFeedStore)
	adminWorkshopsH := handlers.NewAdminWorkshopsHandler(workshopsStore, site, campaignsStore, auditLogger, cfg.BaseURL)
	// #0614: type names appear in server-rendered pages, so a type change
	// invalidates the same *seo.Site a listing change does.
	// #0677: one instance each, shared with the /api/v1 lookups below.
	eventTypesStore := eventtypes.NewStore(pool)
	venuesStore := venues.NewStore(pool)
	adminEventTypesH := handlers.NewAdminEventTypesHandler(eventTypesStore, auditLogger, site)
	adminVenuesH := handlers.NewAdminVenuesHandler(venuesStore, auditLogger, site)
	publicWorkshopsH := handlers.NewPublicWorkshopsHandler(workshopsStore, interestsStore)
	// #0274: aggregate list counts for the home page's live CRT screen.
	// subscribersStore now also backs #0393's per-interest active-subscriber
	// breakdown (ActiveInterestCounts) — same stateless-wrapper-over-the-
	// shared-pool reuse as interestsStore's two call sites above.
	publicListStatsH := handlers.NewPublicListStatsHandler(subscribersStore)

	// CRT session commands (#0393): the home hero's CRT screen, moved from
	// the hard-coded CRT_SESSION array into rows. crtStore is a stateless
	// wrapper over the shared pool, backing both the admin CRUD and the
	// public read below — same convention as interestsStore's reuse above.
	crtStore := crt.NewStore(pool)
	adminCrtCommandsH := handlers.NewAdminCrtCommandsHandler(crtStore, auditLogger)
	publicCrtSessionH := handlers.NewPublicCrtSessionHandler(crtStore)

	// Outreach connections (#0564): the ShortLinks client and the Bluesky,
	// Mastodon and Discord (#0739) posters are built from values saved in admin Settings, with the
	// environment variables as a per-field fallback, and rebuilt in place when
	// a value is saved. A group whose credentials are incomplete stays
	// unconfigured (the panel reports itself unavailable, and posting falls
	// back to manual). A malformed value leaves only its own group
	// unconfigured, with one warning that names the group and never a value, so
	// the admin can still reach the Settings screen that fixes it; only a
	// failed database read fails boot.
	conns := outreachconn.NewManager(outreachconn.NewStore(pool), map[string]string{
		outreachconn.KeyShortLinksBaseURL:  cfg.ShortLinksBaseURL,
		outreachconn.KeyShortLinksAPIToken: cfg.ShortLinksAPIToken,
		outreachconn.KeyBlueskyHandle:      cfg.BlueskyHandle,
		outreachconn.KeyBlueskyAppPassword: cfg.BlueskyAppPassword,
		outreachconn.KeyBlueskyPDSURL:      cfg.BlueskyPDSURL,
		outreachconn.KeyMastodonBaseURL:    cfg.MastodonBaseURL,
		outreachconn.KeyMastodonToken:      cfg.MastodonToken,
		outreachconn.KeyDiscordWebhookURL:  cfg.DiscordWebhookURL,
	}, slog.Default(), outreachConnOptions(cfg.BaseURL)...)
	if err := conns.Reload(ctx); err != nil {
		return fmt.Errorf("outreach connections: %w", err)
	}
	// The warning names environment variables, so it is only accurate when no
	// saved value can be completing the pair.
	if !conns.HasDatabaseValues() {
		warnPartialPostingCredentials(cfg, slog.Default())
	}
	// Built unconditionally, like the outbox worker: SEND_WORKER_ENABLED is
	// about SES, not about posting to social platforms.
	outreachStore := outreach.NewStore(pool)
	// The tracker (#0547) polls engagement and mentions for whichever of the
	// two channels is configured; the publisher starts and stops it.
	// Guide posts' engagement is captured too (#0704).
	guideStore := guideposts.NewStore(pool, outbox.NewStore(pool))
	outreachTracker := outreach.NewTracker(outreach.TrackerDeps{
		Store:    outreachStore,
		Guides:   guideStore,
		Clients:  conns,
		Interval: devTrackerInterval(cfg.BaseURL, os.Getenv("OUTREACH_TRACKER_INTERVAL"), slog.Default()),
		Log:      slog.Default(),
	})
	// Guide posts (#0658): a second social publisher over the same accounts,
	// started and stopped by the Outreach publisher as its Companion. Its
	// Linker is built below, for the admin handler (#0659).
	postImages := outreach.NewPostImages(serverSettings.MediaDir) // #0780: one image loader for both publishers
	guidePublisher := guideposts.NewPublisher(guideposts.PublisherDeps{
		Store:    guideStore,
		Outbox:   outbox.NewStore(pool),
		Settings: store,
		Clients:  conns,
		CardFn:   site.GuideCard,
		Log:      slog.Default(),
		OnPosted: site.Invalidate,
		Images:   postImages,
	})
	outreachPublisher := outreach.NewPublisher(outreach.PublisherDeps{
		Companion:   guidePublisher,
		Tracker:     outreachTracker,
		Store:       outreachStore,
		Outbox:      outbox.NewStore(pool),
		Settings:    store,
		Clients:     conns,
		Images:      postImages,
		CardURLFn:   serverSettings.BlueskyCardURL,
		SiteBaseURL: cfg.BaseURL,
		Log:         slog.Default(),
		OnPosted:    site.Invalidate,
	})
	adminOutreachH := handlers.NewAdminOutreachHandler(outreachStore, outreachStore, outreachStore, workshopsStore, conns.ShortLinker(), auditLogger, cfg.BaseURL, outreachPublisher)
	// #0659: the guide-post admin API, mounted exactly when Outreach is.
	adminGuidePostsH := handlers.NewAdminGuidePostsHandler(guideStore, guideposts.NewLinker(guideStore, conns.ShortLinker()), conns.ShortLinker(), auditLogger, cfg.BaseURL, guidePublisher)
	adminGuidePostsH.SetPostHour(serverSettings.OutreachPostHour)
	adminGuidePostsH.SetSignups(subscribersStore)
	adminGuidePostsH.SetMediaDir(serverSettings.MediaDir)
	// #0745: a send, takedown or feed_hidden change clears the posts feed's
	// caches (the public API's and the SEO ones) through site.Invalidate.
	adminOutreachH.SetFeedChanged(site.Invalidate)
	adminGuidePostsH.SetFeedChanged(site.Invalidate)
	// #0750: on_feed and feed_url on the admin post lists, v1 and ocsf.
	adminGuidePostsH.SetFeedPlacements(postsFeedStore)
	adminOutreachH.SetFeedPlacements(postsFeedStore)
	adminOutreachH.SetGuidePosts(adminGuidePostsH)
	conns.OnChange(func(c outreachconn.Changed) {
		if c.ShortLinks {
			adminOutreachH.ResetShortLinks()
			adminGuidePostsH.ResetShortLinks()
		}
	})
	adminOutreachH.SetPostHour(serverSettings.OutreachPostHour)
	adminOutreachH.SetHashtags(serverSettings.OutreachHashtags)
	adminOutreachH.SetAccounts(conns.Account)
	adminOutreachH.SetCardURL(serverSettings.BlueskyCardURL)
	adminOutreachH.SetEnabledChannels(serverSettings.OutreachChannels)
	// #0678: one Luma checker, shared by the outreach Luma route and the
	// event coverage report, so they share one cache and never fetch twice.
	lumaChecker := luma.NewChecker(serverSettings.LumaCalendarID, "")
	adminOutreachH.SetLuma(lumaChecker)
	adminOutreachH.SetConnections(handlers.NewAdminOutreachConnectionsHandler(conns, auditLogger))

	// Admin image upload (#0433, reopening #0153): constructed
	// UNCONDITIONALLY here, unlike every nil-guarded devstore-gap handler
	// below -- cfg.MediaDir may itself be empty (production enablement is
	// #0465's, not this issue's), but that is a runtime 503 from
	// AdminMediaHandler.Upload, not a reason to omit the route the way
	// STORAGE=json's missing tables are (see serveDevMode's adminMediaH,
	// which IS nil, for that contrast). A misconfigured or not-yet-
	// permissioned directory is logged here at startup via
	// media.CheckWritable rather than only discovered on first upload. The
	// log message itself names no issue number -- AGENTS.md §8's citation
	// guard (internal/handlers/citation_guard_test.go) treats every
	// production string literal as a document an operator reading logs
	// might see, not just SPA-rendered text, so the #0465 citation for
	// "this is the production enablement that fixes it" stays here, in a
	// comment, rather than in the string.
	if err := media.CheckWritable(serverSettings.MediaDir()); err != nil {
		slog.Default().Warn("media directory is not writable -- uploads will be refused until this is fixed in Settings → Server settings", "err", err)
	}
	adminMediaH := handlers.NewAdminMediaHandlerLive(serverSettings.MediaDir, auditLogger)
	settingsH.SetServerSettings(handlers.NewAdminServerSettingsHandler(serverSettings, auditLogger))
	// API tokens (#0652): the admin token routes and the token-only /api/v1/
	// routes. Postgres-only, so dev mode attaches nothing and both 404.
	apiTokensH := handlers.NewAPITokensHandler(apitokens.NewStore(pool), auditLogger)
	settingsH.SetAPITokens(apiTokensH)
	// #0684: expired Idempotency-Keys are swept once at startup as well as
	// by every idempotent request, so the table does not wait on traffic.
	// #0686: bounded, so a slow database cannot hold up startup.
	const startupSweepTimeout = 10 * time.Second
	sweepCtx, cancelSweep := context.WithTimeout(ctx, startupSweepTimeout)
	if n, err := api.SweepIdempotencyKeys(sweepCtx, pool, time.Now()); err != nil {
		slog.Warn("api: startup idempotency sweep failed", "err", err)
	} else if n > 0 {
		slog.Info("api: swept expired idempotency keys", "count", n)
	}
	cancelSweep()
	// #0675: the /api/v1 operation registry (whoami, the #0652 probe, and
	// #0653's engagement check, #0676's guides and guide posts, which
	// share adminGuidePostsH, and #0677's events and lookups, which share
	// adminWorkshopsH). BuildV1Registry is the one list of v1
	// operations; mountAndServe serves it with api.NewHTTPRouter.
	// #0678: the event coverage service, served to the admin through
	// adminWorkshopsH's routes and to v1 below.
	eventCadenceH := handlers.NewEventCadenceHandler(cadence.NewStore(pool), workshopsStore, eventTypesStore, venuesStore, lumaChecker, auditLogger, cfg.BaseURL)
	adminWorkshopsH.SetCadence(eventCadenceH)
	// #0705: the v1 media operations and their ticket upload route.
	mediaV1 := handlers.NewMediaV1(serverSettings.MediaDir, cfg.BaseURL, auditLogger)
	apiTokensH.SetMediaUpload(mediaV1)
	apiTokensH.SetV1(handlers.BuildV1Registry(
		api.Config{Version: version, Idempotency: api.NewIdempotencyStore(pool)},
		handlers.V1Deps{
			Engagement: outreachStore, BaseURL: cfg.BaseURL, GuidePosts: adminGuidePostsH,
			Workshops: adminWorkshopsH, Venues: venuesStore, EventTypes: eventTypesStore, Interests: interestsStore,
			Cadence: eventCadenceH, Outreach: adminOutreachH, Media: mediaV1,
			Subscribers: subscribersStore,
			Campaigns:   handlers.NewCampaignDrafts(campaignsStore, auditLogger),
		},
	))

	// Admin subscribers screen (#0032, PRD §5.2/§6.2): list/search/detail,
	// manual suppress, clear-complaint, and manual add. manualAdd (subscribeH)
	// lets its Create dispatch through the exact same newSignup/existingSignup
	// path #0026's public endpoint uses — see
	// internal/handlers/admin_subscribers.go's package doc comment.
	adminSubscribersH := handlers.NewAdminSubscribersHandler(subscribersStore, interestsStore, subscribeH, suppressionsStore, store, auditLogger)

	// Admin subscriber import (#0125, PRD §5.2/§6.10): CSV import with
	// recorded consent provenance and batch revocation. importsStore is
	// internal/subscribers' third data-access layer over the shared pool,
	// alongside subscribersStore/suppressionsStore above — see
	// internal/subscribers/imports.go's package doc comment. Reuses
	// interestsStore, the same instance subscribeH/adminInterestsH already
	// share, to resolve an import's optional interest-slug column.
	importsStore := subscribers.NewImportStore(pool)
	adminImportsH := handlers.NewAdminImportsHandler(importsStore, interestsStore, auditLogger)

	// Admin pending-subscriber screen (#0128, PRD §5.2/§6.3): who signed up
	// but never confirmed, and a per-subscriber resend — see
	// internal/handlers/admin_pending.go's package doc comment.
	// outbox.NewStore(pool) is the same stateless wrapper adminDashboardH
	// below constructs its own copy of. store (internal/auth, *auth.Store)
	// is the same mailing.SettingsReader-shaped connection every other
	// settings-reading handler in this file already uses, wired here for
	// #0312's ResendInvitation advisory physical_address pre-check.
	adminPendingH := handlers.NewAdminPendingHandler(subscribersStore, outbox.NewStore(pool), store, auditLogger)

	// Admin suppression-list screen (#0100, PRD §5.2/§6.2): the admin
	// surface over suppressionsStore that #0033 built but never gave a
	// caller — list every row (joined to subscriber status), and reverse
	// one with a required note. A separate handler from adminSubscribersH:
	// a suppression can exist with no subscribers row at all (#0060), so it
	// is not a subscriber sub-resource — see
	// internal/handlers/admin_suppressions.go's package doc comment.
	adminSuppressionsH := handlers.NewAdminSuppressionsHandler(suppressionsStore, subscribersStore, auditLogger)

	// Admin deliverability screen (#0124, PRD §6.9): the consecutive-streak
	// repeated-soft-bounce rule's read side and the per-address
	// email_events history behind it — see
	// internal/handlers/admin_deliverability.go's package doc comment.
	// mailing.NewCampaignStatsStore(pool) is constructed a second time here
	// (campaignStatsStore below, for adminCampaignStatsH, is the other) —
	// both are stateless wrappers over the shared pool, matching this
	// file's own outbox.NewStore(pool)/sesnotify.NewStore(pool) precedent
	// of constructing a cheap wrapper at each call site that needs one
	// rather than threading a single instance through unrelated handlers.
	adminDeliverabilityH := handlers.NewAdminDeliverabilityHandler(
		subscribersStore, subscribersStore, subscribersStore, sesEventsStore, mailing.NewCampaignStatsStore(pool), auditLogger,
	)

	// Admin campaign CRUD (#0041, PRD §5.2/§6.6/§8): create/list/edit
	// campaigns plus the send/cancel status transitions. preflight is nil
	// until #0045 wires in an adapter over its own mailing.Preflight — see
	// internal/handlers/admin_campaigns.go's campaignPreflightChecker doc
	// comment for why that is not a compliance gap (the send worker's own
	// copy of the gate is authoritative regardless). campaignsStore itself
	// is constructed further up, alongside workshopsStore, so
	// adminWorkshopsH's announce shortcut (#0056) and adminCampaignsH here
	// share one instance.
	//
	// audienceStore (#0044, PRD §6.6) is internal/mailing's eligibility
	// engine: the four audience predicates, the dry-run Preview behind GET
	// /admin/campaigns/{id}/audience (adminCampaignAudienceH below), and the
	// send-time re-check #0045's worker will call inside its claim
	// transaction. It is also handed to adminCampaignsH so Send can verify
	// the operator's typed confirm_count against the real audience count
	// (#0041's carried-in TODO) instead of accepting it unverified.
	audienceStore := mailing.NewAudienceStore(pool)

	// SSE event broker: the in-memory pub/sub singleton shared by GET
	// /api/events (eventsH below) and, as of #0048, the send worker's live
	// progress publisher constructed just below. Built here — ahead of
	// newSendWorkerIfEnabled — rather than alongside eventsH further down,
	// specifically so the worker can be wired to it at construction time.
	broker := events.NewBroker()
	eventsH := handlers.NewEventsHandler(broker)

	// Campaign send progress publisher (#0048, PRD §8): the broker-backed
	// implementation of mailing.ProgressPublisher that newSendWorkerIfEnabled
	// wires into WorkerDeps.Progress below, replacing the literal `nil`
	// #0045 left there. Broadcasts over the SAME broker GET /api/events
	// streams from — see internal/handlers/campaign_progress.go's package
	// doc comment for why PublishAll (every connected admin), not Publish
	// (one userID).
	campaignProgressPub := handlers.NewCampaignProgressPublisher(broker, slog.Default())

	// Send worker (#0045, PRD §6.6): the loop that turns queued email_sends
	// rows into delivered mail, and the authoritative copy of the pre-send
	// gate. sendWorker is nil when MAILER_NOOP=true (see
	// newSendWorkerIfEnabled's doc comment) — worker_wiring_test.go proves
	// every branch of that decision. sendStore is non-nil whenever
	// sendWorker would be constructible even if SEND_WORKER_ENABLED=false,
	// so the advisory preflight adapter below still works on an instance
	// that deliberately doesn't run the worker itself (AGENTS.md §10 item
	// 4's "exactly one instance runs the worker" scaling story).
	sendStore := newSendStoreIfEnabled(cfg, pool, audienceStore, store)
	// campaignStatsStore and outbox.NewStore(pool) are both cheap, stateless
	// wrappers over the shared pool (the same instance campaignStatsStore
	// below, constructed again there for adminCampaignStatsH, and every
	// other outbox.NewStore(pool) call site in this file) — constructed
	// inline here rather than hoisting either above this call, since
	// #0124's breaker is the only reason the worker needs them and neither
	// carries state that would make sharing one instance matter.
	sendWorker, err := newSendWorkerIfEnabled(cfg, sendStore, audienceStore, auditLogger, sesSender, store, campaignProgressPub, subscribersStore, mailing.NewCampaignStatsStore(pool), outbox.NewStore(pool), site, slog.Default())
	if err != nil {
		return fmt.Errorf("opencircuit: constructing send worker: %w", err)
	}

	// Outbox worker (#0126, PRD §6.11): drains internal/outbox's
	// outbound_queue — confirmation/already-subscribed mail from
	// subscribeH below, and registration/recovery/sessions-revoked mail
	// from internal/auth, all durable now instead of an in-process
	// goroutine lost on a crash. See newOutboxWorker's own doc comment for
	// why this runs unconditionally (no SEND_WORKER_ENABLED-shaped gate).
	// auditLogger (constructed above) is #0503's retention sweep riding the
	// worker's existing poll loop — always wired on the Postgres path, the
	// same "every instance runs it" topology the worker itself has.
	outboxWorker, err := newOutboxWorker(pool, sesSender, store, auditLogger, cfg, slog.Default())
	if err != nil {
		return fmt.Errorf("opencircuit: constructing outbox worker: %w", err)
	}

	adminCampaignsH := handlers.NewAdminCampaignsHandler(campaignsStore, handlers.NewCampaignPreflightChecker(sendStore), audienceStore, auditLogger)
	// #0643: the editor's "Add upcoming events" button.
	adminCampaignsH.SetUpcomingEvents(handlers.NewAdminNewsletterEventsHandler(campaignsStore, workshopsStore, outreachStore, outreachStore, conns.ShortLinker(), auditLogger, cfg.BaseURL))
	adminCampaignAudienceH := handlers.NewAdminCampaignAudienceHandler(audienceStore)

	// Public campaign archive read routes (#0123, PRD §6.8): GET
	// /api/archive and GET /api/archive/{slug} -- reuses the exact same
	// campaignsStore instance every other campaign handler above does, so
	// a campaign's slug/archive_status is read from one source of truth.
	publicArchiveH := handlers.NewPublicArchiveHandler(campaignsStore)

	// Admin archive toggle (#0123): PATCH /admin/campaigns/{id}/archive,
	// published <-> withheld. Same campaignsStore, same auditLogger every
	// other admin campaign handler above uses. site (#0319) is the SAME
	// *seo.Site instance adminWorkshopsH already invalidates through, so a
	// withhold or re-publish clears the meta/sitemap caches immediately
	// instead of lingering for up to defaultCacheTTL — see
	// internal/handlers/admin_campaign_archive.go's package doc comment,
	// "Cache invalidation (#0319)".
	adminCampaignArchiveH := handlers.NewAdminCampaignArchiveHandler(campaignsStore, auditLogger, site)

	// Admin campaign read-only preflight (#0047, PRD §5.2/§6.6): GET
	// .../preflight, the compose UI's dry-run evaluation of #0045's send
	// gate — same mailing.Preflight function, same SendStore.GatherPreflight
	// read, as the advisory checker adminCampaignsH.Send uses and the
	// worker's own authoritative copy. nil when sendStore is nil
	// (MAILER_NOOP=true — see newSendStoreIfEnabled): adminRoutes omits its
	// one route in that case, mirroring adminCampaignsH's own preflight
	// nil-tolerance.
	var adminCampaignPreflightH *handlers.AdminCampaignPreflightHandler
	if sendStore != nil {
		adminCampaignPreflightH = handlers.NewAdminCampaignPreflightHandler(sendStore, campaignsStore, store, cfg.EmailFrom)
	}

	// Admin campaign stats (#0049, PRD §11): GET .../stats, the per-campaign
	// outcome screen (counts by send status, bounce/complaint counts
	// reconciled from email_events, failed sends with error messages).
	// Deliberately NOT gated on sendStore/MAILER_NOOP like
	// adminCampaignPreflightH above — a stats read has no dependency on
	// whether THIS instance can send (see
	// internal/mailing/campaign_stats.go's package doc comment) — so it is
	// always constructed alongside campaignsStore whenever Postgres is in
	// use.
	campaignStatsStore := mailing.NewCampaignStatsStore(pool)
	adminCampaignStatsH := handlers.NewAdminCampaignStatsHandler(campaignStatsStore, campaignsStore)

	// Admin overview dashboard (#0061, PRD §5.2): GET /admin/overview, the
	// /admin landing screen. Reuses subscribersStore, interestsStore,
	// campaignsStore, campaignStatsStore, and store (settings) constructed
	// above rather than building any new store — see
	// internal/handlers/admin_dashboard.go's package doc comment for why
	// every figure it reads is already a single aggregate query on an
	// existing store. cfg.SESSandbox is the manually-set operational flag
	// that field's own doc comment (internal/config/config.go) explains.
	// outbox.NewStore(pool) (#0126) is a stateless wrapper over the shared
	// pool, like every other store here — safe to construct a second
	// instance alongside newOutboxWorker's own.
	adminDashboardH := handlers.NewAdminDashboardHandler(
		subscribersStore, interestsStore, campaignsStore, campaignStatsStore, store, outbox.NewStore(pool), cfg.SESSandbox,
	)
	adminDashboardH.SetSESSandboxSource(serverSettings.SESSandbox)

	// Admin build info (#0516): GET /admin/version — the same version and
	// commitHash variables the --version output reads (criterion 2), plus
	// the schema_migrations stamp via db.SchemaReader (criterion 6's
	// decided "yes": "which code" and "which schema" are two halves of the
	// same deploy question). Registered unconditionally through adminRoutes,
	// so the wiring test's authorization proof covers it like every other
	// admin route.
	adminVersionH := handlers.NewAdminVersionHandler(version, commitHash, &db.SchemaReader{Pool: pool})

	// Admin campaign preview and test send (#0046, PRD §5.2/§6.6): POST
	// .../preview (render without sending) and POST .../test (a real send
	// to the requesting admin's own address, through a dedicated synthetic
	// subscriber row — see internal/handlers/admin_campaign_preview.go's
	// package doc comment). subscribersStore, store (mailing.SettingsReader
	// for physical_address), and sesSender are all already constructed
	// above for the subscribe/send-worker paths; reused here rather than
	// building a second copy of any of them. sesSender is the SAME
	// mailing.Mailer the send worker uses (including under MAILER_NOOP=true,
	// where it is the log-only noOpMailingMailer) — never nil in
	// production, so a test send behaves exactly like every other outbound
	// path in this project under MAILER_NOOP.
	adminCampaignPreviewH := handlers.NewAdminCampaignPreviewHandler(
		campaignsStore, subscribersStore, store, mailing.MarkdownCampaignRenderer{}, sesSender, auditLogger,
		cfg.BaseURL, cfg.EmailListDomain, cfg.EmailFrom,
	)

	// Public interests read (#0029, PRD §6.1/§7.3): GET /api/interests, the
	// checkbox-grid source for SubscribeForm.svelte and PreferenceCenter.svelte.
	// Deliberately calls ListActive (never ListAll, which is admin-only via
	// adminInterestsH above) — see public_interests.go's package doc comment.
	publicInterestsH := handlers.NewPublicInterestsHandler(interestsStore)

	// Preference center (#0031, PRD §6.4): GET/PATCH /api/preferences,
	// token-authenticated by manage_token. See preferences.go's package doc
	// comment for why "Unsubscribe from everything" rides the same PATCH
	// route instead of a new one.
	preferencesH := handlers.NewPreferencesHandler(subscribersStore, interestsStore, auditLogger, nil)

	// Confirmation (#0030, PRD §6.3): POST /api/subscribe/confirm completes
	// double opt-in. A new handler/file rather than an addition to
	// subscribe.go — see confirm.go's package doc comment.
	confirmH := handlers.NewConfirmHandler(subscribersStore, interestsStore, auditLogger, slog.Default())

	// One-click unsubscribe (#0034, PRD §6.5 path 1, RFC 8058): GET/POST
	// /api/unsubscribe. Reuses subscribersStore (its FindByManageToken,
	// Unsubscribe, and RotateManageToken) — no new store construction
	// needed. See unsubscribe.go's package doc comment for why this route
	// carries no session/CSRF guard and why GET/POST behave so differently.
	unsubscribeH := handlers.NewUnsubscribeHandler(subscribersStore, auditLogger, nil, slog.Default())

	// SES bounce/complaint event ingestion (#0038, PRD §6.7): POST
	// /api/ses/notifications, an SNS HTTPS subscription endpoint.
	// sesVerifier (internal/sesnotify, #0037) is the trust boundary —
	// signature + TopicArn allowlist — checked before anything in the body
	// is acted on. sesEventsStore (constructed above, alongside
	// adminSubscribersH) backs the raw email_events log; the handler also
	// reuses subscribersStore/suppressionsStore constructed above so its
	// per-message transaction (pool.Begin, passed directly: see
	// ses_notifications.go's package doc comment for why these three
	// stores are held concretely rather than behind narrow interfaces)
	// writes the event row, the suppression row, and the subscriber status
	// change atomically — #0033's hard block. store (internal/auth) backs
	// #0039's soft-bounce threshold/window settings — a genuine narrow
	// interface, unlike the three stores above (see soft_bounce.go).
	sesVerifier := sesnotify.NewVerifier(cfg.AWSRegion, cfg.SESEventsTopicARN, slog.Default())
	sesNotifyH := handlers.NewSESNotificationsHandler(
		sesVerifier, pool, sesEventsStore, subscribersStore, suppressionsStore, store, auditLogger, slog.Default(),
	)

	// Inbound mailto: unsubscribe (#0058, PRD §6.5 path 3): POST
	// /api/ses/inbound, a SECOND SNS HTTPS subscription endpoint over a
	// DIFFERENT topic (SESInboundTopicARN, opencircuit-inbound-mail) from
	// sesVerifier above — see ses_inbound.go's package doc comment for why
	// reusing sesVerifier's topic would let the two endpoints' messages
	// satisfy each other's TopicArn check. inboundObjects (internal/inbound,
	// #0057) fetches/deletes the S3 object a matched message names;
	// constructing it only needs cfg.AWSRegion (always set) — an empty
	// SESInboundBucket (the bucket #0057 creates does not exist yet,
	// AGENTS.md §10) means Fetch/Delete calls fail operationally rather
	// than at boot, matching sesInboundVerifier's empty-topic-ARN
	// reject-everything convention just below. subscribersStore
	// (constructed above) is reused directly — a mailto unsubscribe touches
	// only that one table, unlike #0038's handler, so no cross-store
	// transaction is needed here (see ses_inbound.go's package doc
	// comment).
	inboundObjects, err := inbound.NewS3Store(ctx, cfg)
	if err != nil {
		return fmt.Errorf("constructing inbound S3 store: %w", err)
	}
	inboundObjects.SetBucketSource(serverSettings.SESInboundBucket)
	sesInboundVerifier := sesnotify.NewVerifier(cfg.AWSRegion, cfg.SESInboundTopicARN, slog.Default())
	sesInboundH := handlers.NewSESInboundHandler(
		sesInboundVerifier, inboundObjects, subscribersStore, auditLogger, nil, slog.Default(),
	)

	// broker/eventsH (GET /api/events) were constructed earlier, alongside
	// the send worker's campaign progress publisher — see that comment for
	// why.

	// Current user profile: GET /api/me returns {id, email, is_admin} read
	// straight off the RequireSession-attached context, so the Svelte SPA can
	// gate the admin view. Stateless — no data-layer dependency.
	meH := handlers.NewMeHandler()

	// requireSession guards the authenticated account-management routes; the
	// store satisfies middleware.SessionResolver via ResolveSession.
	requireSession := middleware.RequireSession(store)
	// requireAdmin composes the session guard with the admin check; admin-only
	// routes wrap their handler with requireAdmin(...). RequireSession runs
	// first (attaching the user / answering 401), then RequireAdmin (403 for a
	// non-admin).
	requireAdmin := func(next http.Handler) http.Handler {
		return requireSession(middleware.RequireAdmin(next))
	}

	// devAdminAutoLogin (#0402) is nil — and the handler chain therefore
	// byte-for-byte the same as before this issue — unless an operator has
	// explicitly set DEV_ADMIN_LOGIN=true against a loopback BASE_URL. See
	// newDevAdminAutoLogin's doc comment for the full ordering and the
	// refusal this can return.
	devAdminAutoLogin, err := newDevAdminAutoLogin(ctx, cfg, store, pool, slog.Default())
	if err != nil {
		return err
	}

	return mountAndServe(cfg, pool,
		authH, credsH, settingsH, adminUsersH, adminAuditH, adminInterestsH, adminEventTypesH, adminVenuesH, adminSubscribersH, adminImportsH, adminPendingH, adminSuppressionsH, adminDeliverabilityH, adminCampaignsH, adminCampaignAudienceH, adminCampaignPreviewH, adminCampaignPreflightH, adminCampaignStatsH, adminCampaignArchiveH, adminWorkshopsH, adminMediaH, adminDashboardH, adminVersionH, adminCrtCommandsH, adminOutreachH, eventsH, meH, subscribeH,
		publicInterestsH, preferencesH, confirmH, unsubscribeH, publicWorkshopsH, publicListStatsH, publicCrtSessionH, publicArchiveH, sesNotifyH, sesInboundH, sendWorker, outboxWorker, outreachPublisher, postsFeedStore, site,
		requireSession, requireAdmin, devAdminAutoLogin,
		nil /* ready: only the wiring tests observe listener readiness directly */)
}

// serverSettingsDefaults returns per-instance overrides of serversettings'
// static defaults. A loopback BASE_URL is a dev box with no /var/www/media, so
// the media directory has no default there.
func serverSettingsDefaults(cfg *config.Config) map[string]string {
	if baseURLIsLoopback(cfg.BaseURL) {
		return map[string]string{serversettings.KeyMediaDir: ""}
	}
	return nil
}

// applyBootSettings copies the restart-time server settings into cfg. Values
// are already validated (saved values on write, env values by config.Load),
// and the two required fields keep their env floor, so this cannot leave cfg
// unbootable.
func applyBootSettings(cfg *config.Config, s interface{ Value(string) string }) {
	cfg.EmailFrom = s.Value(serversettings.KeyEmailFrom)
	cfg.EmailReplyTo = s.Value(serversettings.KeyEmailReplyTo)
	cfg.EmailListDomain = s.Value(serversettings.KeyEmailListDomain)
	if n, err := strconv.Atoi(s.Value(serversettings.KeySendBatchSize)); err == nil && n > 0 {
		cfg.SendBatchSize = n
	}
}

// baseURLIsLoopback reports whether the given BASE_URL's host is exactly
// "localhost" or "127.0.0.1". Extracted from mailerNoOpAllowed (#0402) so
// newDevAdminAutoLogin's startup gate can reuse the identical predicate
// instead of a second, independently-written one — AGENTS.md §10 records
// mailerNoOpAllowed's guard as correct and not to be weakened, and reusing
// its host check byte-for-byte is the cheapest proof this extraction changed
// nothing about it. An unparseable BASE_URL is treated as disallowed rather
// than erroring here, so every caller gets one uniform "not permitted"
// outcome regardless of why.
func baseURLIsLoopback(baseURL string) bool {
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return host == "localhost" || host == "127.0.0.1"
}

// outreachConnOptions returns the outreach connection manager's options:
// a loopback Discord webhook (cmd/devmocks) validates only when BASE_URL is
// localhost, the same rule checkMailerNoOp enforces (#0740).
func outreachConnOptions(baseURL string) []outreachconn.Option {
	if baseURLIsLoopback(baseURL) {
		return []outreachconn.Option{outreachconn.WithLoopbackWebhooks()}
	}
	return nil
}

// mailerNoOpAllowed reports whether MAILER_NOOP=true is permitted for the
// given BASE_URL: only when its host is exactly "localhost" or "127.0.0.1".
// Carried into #0026 from #0027's review — MAILER_NOOP previously had none
// of the three guards STORAGE=json already uses (explicit opt-in, a loud
// startup warning, a hard refusal on the wrong path); this supplies the
// last two. A one-line wrapper around baseURLIsLoopback (#0402's
// extraction) — its name, doc framing, and TestMailerNoOpAllowed are
// unchanged, so nothing about this guard's behaviour moved.
func mailerNoOpAllowed(baseURL string) bool {
	return baseURLIsLoopback(baseURL)
}

// checkMailerNoOp enforces mailerNoOpAllowed at startup. When MAILER_NOOP is
// unset it is a no-op. When set and disallowed, it returns an error so
// serve() fails clearly instead of silently disabling every outbound email
// the service sends — including #0026's confirmation and
// already-subscribed emails, which the endpoint's uniform 202 makes
// otherwise invisible to any caller. When set and allowed, it logs a single
// slog.Warn so the operator has a durable record that email is disabled,
// even though nothing about the request path can surface it.
func checkMailerNoOp(cfg *config.Config, logger *slog.Logger) error {
	if !cfg.MailerNoOp {
		return nil
	}
	if !mailerNoOpAllowed(cfg.BaseURL) {
		return fmt.Errorf("opencircuit: MAILER_NOOP=true is only permitted when BASE_URL's host is localhost or 127.0.0.1 (got %q)", cfg.BaseURL)
	}
	logger.Warn("opencircuit: MAILER_NOOP=true — outbound email is disabled; messages are logged instead of sent (refused outside localhost/127.0.0.1)")
	return nil
}

// newDevAdminAutoLogin builds the Postgres-path dev-admin bypass (#0402):
// off by default, refused outside a loopback BASE_URL exactly like
// checkMailerNoOp above, and never creating the admin account it targets.
// Returns (nil, nil) when DEV_ADMIN_LOGIN is unset/false — a nil
// outerMiddleware, which is what servePostgres already passed before this
// issue, so the production handler chain is byte-for-byte unchanged.
//
// Order matters and is deliberate:
//
//  1. cfg.DevAdminLogin off ⇒ return immediately. No store or pool access at
//     all on this branch — a testable property (see devadmin_test.go's nil
//     store/pool case).
//  2. baseURLIsLoopback(cfg.BaseURL) — checked BEFORE any store or pool use,
//     so a misconfigured production BASE_URL fails here rather than after
//     a database round trip. Reuses mailerNoOpAllowed's own predicate
//     (AGENTS.md §10: that guard is correct and must not be weakened; #0402
//     extracted baseURLIsLoopback out of it rather than writing a second,
//     independently-maintained host check).
//  3. Resolve the configured ADMIN_EMAIL via store.LookupUserByEmail. On
//     auth.ErrUserNotFound, the error names both the address AND the fix
//     (opencircuit seed / scripts/db-reset.sh) — this mode must NEVER
//     create the row itself; cmd/opencircuit/seed.go's ensureAdminUser is
//     the one place a user is created. On a deactivated account, the error
//     says so. Neither of these checks reads acct.IsAdmin — LookupUserByEmail
//     doesn't select it — because RequireAdmin remains the sole decider of
//     admin-ness: a non-admin ADMIN_EMAIL still boots into this mode and
//     still gets a legible 403 on admin routes, exactly as it would with a
//     real session.
//  4. Exactly one slog.Warn, mirroring DevAutoLogin's "NEVER run this in
//     production" wording, plus the loopback refusal this mode carries that
//     DevAutoLogin does not.
//  5. Build the minter closure over store/pool/acct.ID: auth.NewSessionToken
//     then store.CreateSession(ctx, pool, acct.ID, token, now) — using the
//     REQUEST's context (the minter's own ctx parameter), not the startup
//     ctx this function was called with, since the session must not outlive
//     an unrelated startup context. No new exported auth API is added: both
//     calls are already exported, and *pgxpool.Pool already satisfies
//     CreateSession's unexported querier parameter structurally.
func newDevAdminAutoLogin(ctx context.Context, cfg *config.Config, store *auth.Store, pool *pgxpool.Pool, logger *slog.Logger) (func(http.Handler) http.Handler, error) {
	if !cfg.DevAdminLogin {
		return nil, nil
	}
	if !baseURLIsLoopback(cfg.BaseURL) {
		return nil, fmt.Errorf("opencircuit: DEV_ADMIN_LOGIN=true is only permitted when BASE_URL's host is localhost or 127.0.0.1 (got %q)", cfg.BaseURL)
	}

	email := strings.ToLower(strings.TrimSpace(cfg.AdminEmail))
	acct, err := store.LookupUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, auth.ErrUserNotFound) {
			return nil, fmt.Errorf("opencircuit: DEV_ADMIN_LOGIN=true but ADMIN_EMAIL %q has no users row — run `opencircuit seed` to create just that row, or scripts/db-reset.sh if you want to drop and rebuild the whole database first", email)
		}
		return nil, fmt.Errorf("opencircuit: DEV_ADMIN_LOGIN=true: looking up ADMIN_EMAIL %q: %w", email, err)
	}
	if !acct.Active {
		return nil, fmt.Errorf("opencircuit: DEV_ADMIN_LOGIN=true but ADMIN_EMAIL %q's account is deactivated", email)
	}

	logger.Warn("DEV MODE: DEV_ADMIN_LOGIN=true — every request will be authenticated as the configured admin; NEVER run this in production (refused outside localhost/127.0.0.1)",
		"admin_email", email)

	minter := func(mintCtx context.Context) (string, time.Time, error) {
		token, err := auth.NewSessionToken()
		if err != nil {
			return "", time.Time{}, fmt.Errorf("dev admin auth: minting session token: %w", err)
		}
		expiresAt, err := store.CreateSession(mintCtx, pool, acct.ID, token, time.Now())
		if err != nil {
			return "", time.Time{}, fmt.Errorf("dev admin auth: creating session: %w", err)
		}
		return token, expiresAt, nil
	}

	return middleware.DevAdminAutoLogin(store, minter, true), nil
}

// newSESSender decides which mailing.Mailer backs sesSender for this
// instance's Postgres path (#0472). Three outcomes, in order:
//
//  1. MAILER_NOOP=true: noOpMailingMailer, unchanged from before this issue
//     — checkMailerNoOp has already refused this outside localhost/127.0.0.1,
//     so reaching here means it's permitted.
//  2. SEND_WORKER_ENABLED=false AND SES_CONFIGURATION_SET is unset:
//     mailing.NewUnconfiguredMailer(), AGENTS.md §10 item 2's prescribed
//     "turn SES off in production" recipe, made to actually work. Before
//     this issue that recipe did not boot at all: case 3 below always ran
//     when MAILER_NOOP was false, and mailing.NewSESMailer refuses to
//     construct without SES_CONFIGURATION_SET, so servePostgres returned an
//     error and the service never started. This case requires BOTH
//     conditions deliberately — SEND_WORKER_ENABLED defaults to true, so an
//     operator who merely forgets SES_CONFIGURATION_SET (the common
//     misconfiguration this project actually wants to fail loud at boot,
//     per docs/configuration.md) still hits case 3 and gets today's clear
//     construction error, not a silently degraded instance. Checking only
//     cfg.SESConfigurationSet (not AWS_REGION or EMAIL_FROM, the other two
//     mailing.NewSESMailer validates) is sufficient: both of those are
//     already unconditionally required by config.Load, so by the time a
//     *config.Config reaches here they can never be empty — SES_CONFIGURATION_SET
//     is the only one of the three NewSESMailer checks that config.Load
//     does not also enforce.
//  3. Otherwise: the real mailing.NewSESMailer(ctx, cfg), unchanged — fails
//     construction loudly (AGENTS.md §10) if SES_CONFIGURATION_SET is
//     missing here despite case 2's guard, which cannot happen given (2)'s
//     reasoning but is left to NewSESMailer's own check rather than assumed.
//
// UnconfiguredMailer's Send always errors (unlike noOpMailingMailer's, which
// always succeeds) — see that type's doc comment for why this is "fails
// loudly at the point of send," not a second silent-discard path.
func newSESSender(ctx context.Context, cfg *config.Config) (mailing.Mailer, error) {
	if cfg.MailerNoOp {
		return noOpMailingMailer{}, nil
	}
	if !cfg.SendWorkerEnabled && cfg.SESConfigurationSet == "" {
		return mailing.NewUnconfiguredMailer(), nil
	}
	return mailing.NewSESMailer(ctx, cfg)
}

// noOpMailingMailer implements mailing.Mailer by logging the message instead
// of sending it, mirroring auth.NoOpMailer's approach but at the
// internal/mailing.Message level #0026's subscribe handler depends on
// directly. internal/mailing has no no-op implementation of its own to
// reuse here (RecordingMailer exists for tests, not for a "log to stdout in
// dev" mode), and adding one there is out of #0026's scope — this endpoint
// only calls internal/mailing, it does not modify it. Only ever constructed
// when checkMailerNoOp has already confirmed MAILER_NOOP=true is permitted.
type noOpMailingMailer struct{}

// Send logs the message instead of delivering it, returning a fake message
// ID (never "", so callers can't mistake it for a zero value indicating
// failure).
//
// #0277: this used to log only msg.Subject. Every transactional mail path
// (registration, recovery, welcome, sessions-revoked, admin alerts) and the
// campaign send/test-send paths drain through this method under
// MAILER_NOOP=true — including registration/recovery, which #0260 moved
// onto outbound_queue and out of auth.SESMailer's own (never-logging)
// Send. Since the token/magic-link is rendered into the body, not the
// subject, dropping the body here made MAILER_NOOP=true silently stop
// doing the one thing local development needs it for: recovering the link
// without reading outbound_queue by hand in psql. Logged for every kind,
// unconditionally — a per-kind allowlist would reintroduce this exact bug
// for the next kind added. Falls back to HTMLBody only in the defensive
// case TextBody is empty; every Build*Email helper in internal/mailing
// sets both.
func (noOpMailingMailer) Send(_ context.Context, msg mailing.Message) (string, error) {
	body := msg.TextBody
	if body == "" {
		body = msg.HTMLBody
	}
	log.Printf("MAILER_NOOP: email to %s: %s\n%s", msg.To, msg.Subject, body)
	return "noop", nil
}

// newSendStoreIfEnabled constructs the send worker's own data-access layer
// (#0045) whenever outbound email is genuinely configured. It exists as its
// own function — rather than inlined in servePostgres — so
// worker_wiring_test.go can exercise this decision directly, and so
// adminCampaignsH's preflight adapter (handlers.NewCampaignPreflightChecker)
// can be wired from the same *mailing.SendStore the worker itself uses,
// which is what makes the advisory HTTP check and the worker's own
// authoritative check gather PreflightInput identically.
//
// Returns nil under MAILER_NOOP=true, matching mailing.NewWorker's own
// refusal — see newSendWorkerIfEnabled below for why: nothing about
// SEND_WORKER_ENABLED affects this decision, because the advisory preflight
// checker is useful even on an instance that (per AGENTS.md §10 item 4's
// scaling story) does not itself run the worker.
func newSendStoreIfEnabled(cfg *config.Config, pool *pgxpool.Pool, audienceStore *mailing.AudienceStore, settings mailing.SettingsReader) *mailing.SendStore {
	if cfg.MailerNoOp {
		return nil
	}
	return mailing.NewSendStore(pool, audienceStore, settings, mailing.MarkdownCampaignRenderer{}, cfg.BaseURL, cfg.EmailListDomain, cfg.EmailReplyTo)
}

// newSendWorkerIfEnabled constructs the send worker, or returns (nil, nil)
// when it must not run on THIS instance:
//
//   - MAILER_NOOP=true: refused, matching mailing.NewWorker's own doc
//     comment — noOpMailingMailer.Send returns the literal message id
//     "noop", and writing that into email_sends.ses_message_id would poison
//     #0038's bounce/complaint join key and #0049's stats with rows that
//     claim to have been delivered.
//   - SEND_WORKER_ENABLED=false: the scaling knob #0045's plan §1
//     describes — if the site is ever scaled to two instances, exactly one
//     of them sets this true.
//
// A single slog.Warn records either refusal, since nothing about the
// request path can otherwise surface "campaigns will not send" to an
// operator.
func newSendWorkerIfEnabled(cfg *config.Config, sendStore *mailing.SendStore, audienceStore *mailing.AudienceStore, auditLogger *audit.Logger, mailer mailing.Mailer, settings mailing.SettingsReader, progress mailing.ProgressPublisher, events *subscribers.Store, stats *mailing.CampaignStatsStore, outboxStore *outbox.Store, archiveCache mailing.ArchiveCacheInvalidator, log *slog.Logger) (*mailing.Worker, error) {
	if cfg.MailerNoOp {
		log.Warn("opencircuit: MAILER_NOOP=true — the send worker will not start; scheduled campaigns will not send")
		return nil, nil
	}
	if !cfg.SendWorkerEnabled {
		log.Info("opencircuit: SEND_WORKER_ENABLED=false — this instance will not run the send worker")
		return nil, nil
	}
	if sendStore == nil {
		// Unreachable in production (sendStore is nil only under
		// MAILER_NOOP, already handled above) — defensive rather than a
		// nil-pointer panic inside mailing.NewWorker.
		return nil, fmt.Errorf("opencircuit: send worker enabled but SendStore was not constructed")
	}
	return mailing.NewWorker(mailing.WorkerDeps{
		Store:          sendStore,
		Audience:       audienceStore,
		Audit:          auditLogger,
		Mailer:         mailer,
		Render:         mailing.MarkdownCampaignRenderer{},
		Settings:       settings,
		Progress:       progress,     // #0048: the broker-backed implementation, or nil (matching every call site's nil-tolerance) in tests that pass none
		ArchiveCache:   archiveCache, // #0319: the same *seo.Site adminWorkshopsH/adminCampaignArchiveH invalidate through
		Events:         events,       // #0126: campaign_sent
		Stats:          stats,        // #0124: the circuit breaker's own rate read
		Outbox:         outboxStore,
		AdminEmail:     cfg.AdminEmail, // #0124: the alert recipient; empty skips the enqueue (AGENTS.md §10 item 4)
		BaseURL:        cfg.BaseURL,
		ListDomain:     cfg.EmailListDomain,
		FromAddr:       cfg.EmailFrom,
		ReplyTo:        cfg.EmailReplyTo,
		EnvMaxSendRate: cfg.MaxSendRate,
		BatchSize:      cfg.SendBatchSize,
		Log:            log,
	})
}

// newOutboxWorker constructs #0126's transactional-mail worker
// (internal/mailing.OutboxWorker), draining internal/outbox. Unlike
// newSendWorkerIfEnabled (the campaign worker), this always runs whenever
// Postgres is in use — there is no SEND_WORKER_ENABLED-shaped scaling knob
// here, deliberately: transactional mail (signup confirmations, password
// recovery) is core functionality with no per-instance drain-order concern
// the way one campaign's SKIP LOCKED claim has, so every instance running
// it is the correct topology, not something that needs exactly one
// instance opted in. mailer is sesSender — the SAME mailing.Mailer the
// campaign send worker and #0046's test-send handler use, including under
// MAILER_NOOP=true (the no-op logger), so transactional mail behaves like
// every other outbound path in this project under that flag. auditLogger is
// wired as the worker's #0503 retention sweep (inbound-address redaction,
// one idempotent UPDATE per pass) — non-nil on every Postgres serve path,
// since the sweep is policy, not an optional feature; the in-memory dev
// store never reaches this constructor (serveDevMode leaves outboxWorker
// nil), and the devstore has no audit_log for it to sweep anyway.
func newOutboxWorker(pool *pgxpool.Pool, mailer mailing.Mailer, settings mailing.SettingsReader, auditLogger *audit.Logger, cfg *config.Config, log *slog.Logger) (*mailing.OutboxWorker, error) {
	return mailing.NewOutboxWorker(mailing.OutboxWorkerDeps{
		Store:          outbox.NewStore(pool),
		Events:         subscribers.NewStore(pool),
		Audit:          auditLogger,
		Mailer:         mailer,
		Settings:       settings,
		BaseURL:        cfg.BaseURL,
		ListDomain:     cfg.EmailListDomain,
		EnvMaxSendRate: cfg.MaxSendRate,
		Log:            log,
	})
}

// serveDevMode boots the app without PostgreSQL using the in-memory dev store.
// All handler interfaces are satisfied by *devstore.Store or its companion
// types. The Postgres connect, pgxpool, and migration paths are entirely skipped.
func serveDevMode(cfg *config.Config) error {
	log.Printf("opencircuit: STORAGE=json — starting with in-memory dev store (no Postgres)")

	ds := devstore.New(cfg.AdminEmail)

	// SEO site (#0019/#0020, threaded through #0054): dev mode has no
	// workshopsStore to adapt (internal/devstore has no workshops-table
	// backing -- see adminWorkshopsH/publicWorkshopsH's own nil comments
	// below), so the WorkshopSource stays nil here, same as before #0054 --
	// /events/{slug} and the sitemap's workshop portion fall back to
	// their documented generic defaults (seo.WorkshopSource's doc comment).
	// The ArchiveSource argument (#0123) is nil for the identical reason --
	// internal/devstore has no email_campaigns-table backing either.
	site, err := buildSEOSite(cfg, nil, nil)
	if err != nil {
		return err
	}

	// WebAuthn is still needed for the config but auth routes are stubbed.
	// In dev mode WebAuthnRPID/Origin may be empty; provide localhost defaults.
	if cfg.WebAuthnRPID == "" {
		cfg.WebAuthnRPID = "localhost"
	}
	if cfg.WebAuthnRPOrigin == "" {
		cfg.WebAuthnRPOrigin = fmt.Sprintf("http://localhost:%d", cfg.Port)
	}

	// Auth handler — registration/login/recovery are all stubs in dev mode.
	// Logout still works (deletes the dev session cookie).
	authH := handlers.NewAuthHandler(
		devstore.DevRegistrar{},
		devstore.NewDevLoginService(ds),
		devstore.DevRecoverer{},
		slog.Default(),
	)

	// Credential, settings, user-management, and audit handlers use the dev store.
	credsH := handlers.NewCredentialsHandler(ds, nil /* no audit in dev */)
	settingsH := handlers.NewSettingsHandler(ds, nil)
	adminUsersH := handlers.NewAdminUsersHandler(ds, nil)
	adminAuditH := handlers.NewAdminAuditHandler(ds)

	// SSE broker.
	broker := events.NewBroker()
	eventsH := handlers.NewEventsHandler(broker)

	meH := handlers.NewMeHandler()

	// Session middleware backed by the dev store.
	requireSession := middleware.RequireSession(ds)
	requireAdmin := func(next http.Handler) http.Handler {
		return requireSession(middleware.RequireAdmin(next))
	}

	// Dev-only auto-login middleware: on every request whose credential does
	// not resolve to a live session, mint a dev session for the seeded mock
	// admin and set it on the request so RequireSession accepts it
	// immediately — no passkey ceremony needed. ds is passed twice: once as
	// the devSessionCreator that mints sessions, once as the SessionResolver
	// that validates them (it already satisfies both, since requireSession
	// above is built from the same ds). The hard guardrails (cfg.DevMode()
	// and non-nil resolver) are enforced inside DevAutoLogin.
	devAutoLogin := middleware.DevAutoLogin(ds, ds, cfg.DevMode())

	// Subscribe (#0026) has no dev-store backing yet: internal/devstore's own
	// doc comment says subscriber/interest fakes are "added incrementally as
	// those later phases land", and this pass's lane is
	// internal/subscribers, internal/handlers, internal/interests, and this
	// file — not internal/devstore. Passing nil here (mountAndServe only
	// registers POST /api/subscribe when non-nil) means STORAGE=json keeps
	// booting and serving every other route exactly as before; only the
	// subscribe endpoint is unavailable in dev mode until a devstore
	// backing lands.
	var subscribeH *handlers.SubscribeHandler

	// Admin interests CRUD (#0024) has the same devstore gap as subscribeH
	// above — internal/devstore has no interests-table backing yet. Passing
	// nil here (mountAndServe only registers /admin/interests* when
	// non-nil) leaves every other admin route working in STORAGE=json mode.
	var adminInterestsH *handlers.AdminInterestsHandler

	// Admin event types (#0613) have the same devstore gap as adminInterestsH:
	// nil here leaves every other admin route working in STORAGE=json mode.
	var adminEventTypesH *handlers.AdminEventTypesHandler
	var adminVenuesH *handlers.AdminVenuesHandler

	// Admin subscribers screen (#0032) has the same devstore gap as
	// adminInterestsH/subscribeH above — internal/devstore has no
	// subscribers-table backing, and this handler's manual-add path needs a
	// real subscribeH anyway (nil here). Passing nil leaves every other admin
	// route working in STORAGE=json mode; adminRoutes omits its four routes
	// when nil, mirroring adminInterestsH's own nil-guard.
	var adminSubscribersH *handlers.AdminSubscribersHandler

	// Admin subscriber import (#0125) has the same devstore gap as
	// adminSubscribersH above — internal/devstore has no
	// subscribers/subscriber_imports-table backing. Passing nil leaves
	// every other admin route working in STORAGE=json mode; adminRoutes
	// omits its three routes when nil, mirroring adminSubscribersH's own
	// nil-guard.
	var adminImportsH *handlers.AdminImportsHandler

	// Admin pending-subscriber screen (#0128) has the same devstore gap as
	// adminSubscribersH above. Passing nil leaves every other admin route
	// working in STORAGE=json mode; adminRoutes omits its two routes when
	// nil, mirroring adminSubscribersH's own nil-guard.
	var adminPendingH *handlers.AdminPendingHandler

	// Admin suppressions screen (#0100) has the same devstore gap as
	// adminSubscribersH above. Passing nil leaves every other admin route
	// working in STORAGE=json mode; adminRoutes omits its two routes when
	// nil, mirroring adminSubscribersH's own nil-guard.
	var adminSuppressionsH *handlers.AdminSuppressionsHandler

	// Admin deliverability screen (#0124) has the same devstore gap as
	// adminSuppressionsH above — internal/devstore has no subscribers/
	// email_events backing. Passing nil leaves every other admin route
	// working in STORAGE=json mode; adminRoutes omits its three routes
	// when nil, mirroring adminSuppressionsH's own nil-guard.
	var adminDeliverabilityH *handlers.AdminDeliverabilityHandler

	// Admin campaign CRUD (#0041) has the same devstore gap as
	// adminSuppressionsH above. Passing nil leaves every other admin route
	// working in STORAGE=json mode; adminRoutes omits its six routes when
	// nil, mirroring adminSuppressionsH's own nil-guard.
	var adminCampaignsH *handlers.AdminCampaignsHandler

	// Admin campaign audience preview (#0044) has the same devstore gap as
	// adminCampaignsH above — internal/devstore has no subscribers/
	// suppressions/email_campaigns backing. Passing nil leaves every other
	// admin route working in STORAGE=json mode; adminRoutes omits its one
	// route when nil, mirroring adminCampaignsH's own nil-guard.
	var adminCampaignAudienceH *handlers.AdminCampaignAudienceHandler

	// Admin campaign preview and test send (#0046) has the same devstore
	// gap as adminCampaignAudienceH above — internal/devstore has no
	// subscribers/email_campaigns backing. Passing nil leaves every other
	// admin route working in STORAGE=json mode; adminRoutes omits its two
	// routes when nil, mirroring adminCampaignAudienceH's own nil-guard.
	var adminCampaignPreviewH *handlers.AdminCampaignPreviewHandler

	// Admin campaign read-only preflight (#0047) has the same devstore gap
	// as adminCampaignPreviewH above. Passing nil leaves every other admin
	// route working in STORAGE=json mode; adminRoutes omits its one route
	// when nil, mirroring adminCampaignPreviewH's own nil-guard.
	var adminCampaignPreflightH *handlers.AdminCampaignPreflightHandler

	// Admin campaign stats (#0049) has the same devstore gap as
	// adminCampaignPreflightH above. Passing nil leaves every other admin
	// route working in STORAGE=json mode; adminRoutes omits its one route
	// when nil, mirroring adminCampaignPreflightH's own nil-guard.
	var adminCampaignStatsH *handlers.AdminCampaignStatsHandler

	// Workshop CRUD (#0051) has the same devstore gap as adminCampaignStatsH
	// above -- internal/devstore has no workshops/workshop_interests
	// backing. Passing nil leaves every other route working in STORAGE=json
	// mode; adminRoutes omits its four routes when nil, and mountAndServe
	// only registers GET /api/workshops and GET /api/workshops/{slug} when
	// publicWorkshopsH is non-nil, mirroring publicInterestsH's own
	// nil-guard.
	var adminWorkshopsH *handlers.AdminWorkshopsHandler
	var publicWorkshopsH *handlers.PublicWorkshopsHandler

	// Admin image upload (#0433) has no devstore backing either — it has
	// nothing to do with workshops directly, but STORAGE=json has no
	// workshops screen to upload a cover image FROM (obstacle catalogue
	// §11: "STORAGE=json has no workshops at all, not just no mailing
	// list"), so there is no reachable caller for this route in dev mode.
	// adminRoutes omits its one route when nil, mirroring every nil-guard
	// above.
	var adminMediaH *handlers.AdminMediaHandler

	// Public campaign archive (#0123) has the same devstore gap as
	// adminCampaignStatsH above -- internal/devstore has no
	// email_campaigns-table backing. Passing nil leaves every other route
	// working in STORAGE=json mode; mountAndServe only registers
	// GET /api/archive and GET /api/archive/{slug} when publicArchiveH is
	// non-nil, and adminRoutes omits the PATCH .../archive route when
	// adminCampaignArchiveH is nil, mirroring every other nil-guard above.
	var publicArchiveH *handlers.PublicArchiveHandler
	var adminCampaignArchiveH *handlers.AdminCampaignArchiveHandler
	// #0274: nil in dev mode for the same reason -- internal/devstore has no
	// subscribers-table backing, so there are no counts to report.
	var publicListStatsH *handlers.PublicListStatsHandler

	// Admin overview dashboard (#0061) has the same devstore gap as
	// adminCampaignStatsH/adminWorkshopsH above -- it reads subscribers,
	// interests, campaigns, and campaign stats, none of which
	// internal/devstore backs. Passing nil leaves every other admin route
	// working in STORAGE=json mode; adminRoutes omits its one route when
	// nil.
	var adminDashboardH *handlers.AdminDashboardHandler

	// CRT session commands (#0393) have the same devstore gap as
	// adminDashboardH above -- internal/devstore does not implement
	// crtCommandStore/publicCrtCommandStore, so there is no crt_commands-table
	// backing under STORAGE=json. Passing nil leaves every other route
	// working; adminRoutes omits its four routes when adminCrtCommandsH is
	// nil, and mountAndServe only registers GET /api/crt-session when
	// publicCrtSessionH is non-nil, mirroring publicListStatsH's own
	// nil-guard. The SPA's fallback for this exact case is the compiled-in
	// CRT_SESSION constant (web/src/lib/crtScreen.ts) -- see that file's own
	// doc comment.
	var adminCrtCommandsH *handlers.AdminCrtCommandsHandler
	// Outreach (#0544) has the same devstore gap: no outreach tables under
	// STORAGE=json, so the handler is nil and adminRoutes omits its routes.
	var adminOutreachH *handlers.AdminOutreachHandler
	var publicCrtSessionH *handlers.PublicCrtSessionHandler

	// Admin build info (#0516) needs no table backing — version and
	// commitHash are compiled-in strings — so unlike the devstore-gapped
	// handlers above it is constructed in dev mode too, with a nil schema
	// seam: STORAGE=json has no schema_migrations, and the handler omits
	// the schema fields rather than reporting a fabricated value (see
	// internal/handlers/admin_version.go's package doc comment).
	adminVersionH := handlers.NewAdminVersionHandler(version, commitHash, nil)

	// Public interests (#0029), confirm (#0030), preferences (#0031), and
	// one-click unsubscribe (#0034) all have the same devstore gap as
	// subscribeH/adminInterestsH above -- internal/devstore has no
	// interests/subscribers-table backing yet. Passing nil leaves every
	// other route working in STORAGE=json mode; mountAndServe only
	// registers GET /api/interests, POST /api/subscribe/confirm, GET/PATCH
	// /api/preferences, and GET/POST /api/unsubscribe when their handler is
	// non-nil, mirroring subscribeH's own nil-guard.
	var publicInterestsH *handlers.PublicInterestsHandler
	var preferencesH *handlers.PreferencesHandler
	var confirmH *handlers.ConfirmHandler
	var unsubscribeH *handlers.UnsubscribeHandler

	// SES event ingestion (#0038) has the same devstore gap as the handlers
	// above -- internal/devstore has no email_events/subscribers/
	// suppressions backing. Passing nil leaves every other route working in
	// STORAGE=json mode; mountAndServe only registers POST
	// /api/ses/notifications when non-nil.
	var sesNotifyH *handlers.SESNotificationsHandler
	// Inbound mailto: unsubscribe (#0058) has the same devstore gap as
	// sesNotifyH above -- internal/devstore has no subscribers-table
	// backing yet. Passing nil leaves every other route working in
	// STORAGE=json mode; mountAndServe only registers POST
	// /api/ses/inbound when non-nil.
	var sesInboundH *handlers.SESInboundHandler

	// Send worker (#0045) has the same devstore gap as sesNotifyH above —
	// internal/devstore has no email_campaigns/email_sends backing, and the
	// worker is Postgres-only by design (mailing.NewWorker's own doc
	// comment). nil here means mountAndServe's shutdown sequence simply
	// skips the worker-stop step, mirroring every other nil-guarded
	// dev-mode gap.
	var sendWorker *mailing.Worker
	// Outbox worker (#0126) has the same devstore gap: no
	// subscribers/outbound_queue backing under STORAGE=json (see
	// internal/handlers/subscribe.go's STORAGE=json note, AGENTS.md §5).
	var outboxWorker *mailing.OutboxWorker
	// STORAGE=json has no outreach tables, so there is no publisher.
	var outreachPublisher *outreach.Publisher

	return mountAndServe(cfg, ds,
		authH, credsH, settingsH, adminUsersH, adminAuditH, adminInterestsH, adminEventTypesH, adminVenuesH, adminSubscribersH, adminImportsH, adminPendingH, adminSuppressionsH, adminDeliverabilityH, adminCampaignsH, adminCampaignAudienceH, adminCampaignPreviewH, adminCampaignPreflightH, adminCampaignStatsH, adminCampaignArchiveH, adminWorkshopsH, adminMediaH, adminDashboardH, adminVersionH, adminCrtCommandsH, adminOutreachH, eventsH, meH, subscribeH,
		publicInterestsH, preferencesH, confirmH, unsubscribeH, publicWorkshopsH, publicListStatsH, publicCrtSessionH, publicArchiveH, sesNotifyH, sesInboundH, sendWorker, outboxWorker, outreachPublisher, nil, site,
		requireSession, requireAdmin, devAutoLogin,
		nil /* ready: only the wiring tests observe listener readiness directly */)
}

// adminRoute pairs an HTTP method and a Go 1.22 mux path pattern with the
// handler that serves it.
type adminRoute struct {
	method  string
	path    string
	handler http.Handler
}

// adminRoutes is the single, authoritative list of every admin-only route
// (session + is_admin required, PRD §5.2) that mountAndServe registers.
// Both mountAndServe (production wiring) and
// TestMountAndServe_AdminRoutesRequireSessionAndAdmin
// (cmd/opencircuit/admin_wiring_test.go, the real-mux authorization proof)
// call this exact function, so the test enumerates the routes actually
// registered rather than keeping its own hand-written list that could drift
// out of sync with what mountAndServe wires up. A route added here is
// automatically exercised — and its guard automatically proven — by that
// test with no edit to the test itself required.
//
// adminInterestsH, adminSubscribersH, adminImportsH, adminSuppressionsH,
// adminCampaignsH, adminCampaignAudienceH, adminCampaignPreviewH,
// adminCampaignPreflightH, adminCampaignStatsH, adminWorkshopsH,
// adminDashboardH, and adminCrtCommandsH may be nil (dev mode / STORAGE=json
// has no interests/subscribers/crt_commands-table backing yet — see
// mountAndServe's comment on the call site); their routes are simply
// omitted, mirroring mountAndServe's own former nil guard.
func adminRoutes(
	settingsH *handlers.SettingsHandler,
	adminUsersH *handlers.AdminUsersHandler,
	adminAuditH *handlers.AdminAuditHandler,
	adminInterestsH *handlers.AdminInterestsHandler,
	adminEventTypesH *handlers.AdminEventTypesHandler,
	adminVenuesH *handlers.AdminVenuesHandler,
	adminSubscribersH *handlers.AdminSubscribersHandler,
	adminImportsH *handlers.AdminImportsHandler,
	adminPendingH *handlers.AdminPendingHandler,
	adminSuppressionsH *handlers.AdminSuppressionsHandler,
	adminDeliverabilityH *handlers.AdminDeliverabilityHandler,
	adminCampaignsH *handlers.AdminCampaignsHandler,
	adminCampaignAudienceH *handlers.AdminCampaignAudienceHandler,
	adminCampaignPreviewH *handlers.AdminCampaignPreviewHandler,
	adminCampaignPreflightH *handlers.AdminCampaignPreflightHandler,
	adminCampaignStatsH *handlers.AdminCampaignStatsHandler,
	adminCampaignArchiveH *handlers.AdminCampaignArchiveHandler,
	adminWorkshopsH *handlers.AdminWorkshopsHandler,
	adminMediaH *handlers.AdminMediaHandler,
	adminDashboardH *handlers.AdminDashboardHandler,
	adminVersionH *handlers.AdminVersionHandler,
	adminCrtCommandsH *handlers.AdminCrtCommandsHandler,
	adminOutreachH *handlers.AdminOutreachHandler,
) []adminRoute {
	routes := []adminRoute{
		{http.MethodGet, "/admin/settings", http.HandlerFunc(settingsH.List)},
		{http.MethodPatch, "/admin/settings", http.HandlerFunc(settingsH.Patch)},
		{http.MethodGet, "/admin/users", http.HandlerFunc(adminUsersH.List)},
		{http.MethodGet, "/admin/users/{id}", http.HandlerFunc(adminUsersH.Get)},
		{http.MethodPost, "/admin/users/{id}/deactivate", http.HandlerFunc(adminUsersH.Deactivate)},
		{http.MethodPost, "/admin/users/{id}/reactivate", http.HandlerFunc(adminUsersH.Reactivate)},
		{http.MethodGet, "/admin/audit", http.HandlerFunc(adminAuditH.List)},
		// #0516: the running binary's version + embedded commit hash, and
		// (Postgres mode) the schema_migrations stamp. Needs no table
		// backing, so it sits in the unconditional block — never nil — and
		// the loop below puts it behind requireAdmin like every other route
		// here. Criterion 5 (#0516): deliberately an admin-scoped route, NOT
		// a widening of the unauthenticated /health.
		{http.MethodGet, "/admin/version", http.HandlerFunc(adminVersionH.Version)},
	}
	if s := settingsH.ServerSettings(); s != nil {
		routes = append(routes,
			// #0566: operational settings saved in the database.
			adminRoute{http.MethodGet, "/admin/server-settings", http.HandlerFunc(s.Get)},
			adminRoute{http.MethodPatch, "/admin/server-settings", http.HandlerFunc(s.Patch)},
		)
	}
	if t := settingsH.APITokens(); t != nil {
		routes = append(routes,
			// #0652: API token management. Session-only like every admin
			// route; an API token never authenticates here.
			adminRoute{http.MethodGet, "/admin/api-tokens", http.HandlerFunc(t.List)},
			adminRoute{http.MethodPost, "/admin/api-tokens", http.HandlerFunc(t.Create)},
			adminRoute{http.MethodPost, "/admin/api-tokens/{id}/revoke", http.HandlerFunc(t.Revoke)},
		)
	}
	if adminInterestsH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/interests", http.HandlerFunc(adminInterestsH.List)},
			adminRoute{http.MethodPost, "/admin/interests", http.HandlerFunc(adminInterestsH.Create)},
			adminRoute{http.MethodPatch, "/admin/interests/{id}", http.HandlerFunc(adminInterestsH.Patch)},
			adminRoute{http.MethodDelete, "/admin/interests/{id}", http.HandlerFunc(adminInterestsH.Delete)},
		)
	}
	if adminEventTypesH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/event-types", http.HandlerFunc(adminEventTypesH.List)},
			adminRoute{http.MethodPost, "/admin/event-types", http.HandlerFunc(adminEventTypesH.Create)},
			adminRoute{http.MethodPatch, "/admin/event-types/{id}", http.HandlerFunc(adminEventTypesH.Patch)},
			adminRoute{http.MethodDelete, "/admin/event-types/{id}", http.HandlerFunc(adminEventTypesH.Delete)},
		)
	}
	if adminVenuesH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/venues", http.HandlerFunc(adminVenuesH.List)},
			adminRoute{http.MethodPost, "/admin/venues", http.HandlerFunc(adminVenuesH.Create)},
			adminRoute{http.MethodPatch, "/admin/venues/{id}", http.HandlerFunc(adminVenuesH.Patch)},
			adminRoute{http.MethodDelete, "/admin/venues/{id}", http.HandlerFunc(adminVenuesH.Delete)},
		)
	}
	if adminSubscribersH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/subscribers", http.HandlerFunc(adminSubscribersH.List)},
			adminRoute{http.MethodPost, "/admin/subscribers", http.HandlerFunc(adminSubscribersH.Create)},
			adminRoute{http.MethodGet, "/admin/subscribers/{id}", http.HandlerFunc(adminSubscribersH.Get)},
			adminRoute{http.MethodPost, "/admin/subscribers/{id}/suppress", http.HandlerFunc(adminSubscribersH.Suppress)},
			adminRoute{http.MethodPost, "/admin/subscribers/{id}/clear-complaint", http.HandlerFunc(adminSubscribersH.ClearComplaint)},
			// #0059: streamed CSV export. Registered ahead of
			// /admin/subscribers/{id} in file order only for readability —
			// Go 1.22+'s pattern router already prefers the more specific
			// literal segment ("export") over the wildcard ({id}) regardless
			// of registration order, so there is no risk of this being
			// shadowed by the id route or of "export" being parsed as an id.
			adminRoute{http.MethodGet, "/admin/subscribers/export", http.HandlerFunc(adminSubscribersH.Export)},
			// #0060: GDPR/CCPA erasure — hard delete + permanent suppression.
			// Registered on the same {id} literal-vs-wildcard footing as
			// export above; Go 1.22+'s pattern router dispatches by method
			// first, so DELETE /admin/subscribers/{id} coexists safely with
			// GET /admin/subscribers/{id} on the identical path pattern.
			adminRoute{http.MethodDelete, "/admin/subscribers/{id}", http.HandlerFunc(adminSubscribersH.Erase)},
		)
	}
	if adminImportsH != nil {
		routes = append(routes,
			// #0125: CSV import with recorded consent provenance.
			// "/admin/subscribers/import/preview" and
			// "/admin/subscribers/import" are literal segments competing
			// with "/admin/subscribers/{id}" above, on the same
			// literal-vs-wildcard footing as "/admin/subscribers/export" —
			// Go 1.22+'s pattern router prefers the more specific literal
			// regardless of registration order.
			adminRoute{http.MethodPost, "/admin/subscribers/import/preview", http.HandlerFunc(adminImportsH.Preview)},
			adminRoute{http.MethodPost, "/admin/subscribers/import", http.HandlerFunc(adminImportsH.Commit)},
			// Batch revocation lives under /admin/imports/, not
			// /admin/subscribers/ — it targets a subscriber_imports row, not
			// a subscribers row (TargetSubscriberImport vs TargetSubscriber
			// in the audit trail; see admin_subscribers_import.go).
			adminRoute{http.MethodPost, "/admin/imports/{id}/revoke", http.HandlerFunc(adminImportsH.Revoke)},
		)
	}
	if adminPendingH != nil {
		routes = append(routes,
			// #0128: "/admin/subscribers/pending" is a literal segment
			// competing with "/admin/subscribers/{id}" above, on the same
			// literal-vs-wildcard footing as "/admin/subscribers/export" —
			// Go 1.22+'s pattern router prefers the more specific literal
			// regardless of registration order (see that route's own
			// comment above).
			adminRoute{http.MethodGet, "/admin/subscribers/pending", http.HandlerFunc(adminPendingH.List)},
			adminRoute{http.MethodPost, "/admin/subscribers/{id}/resend-confirmation", http.HandlerFunc(adminPendingH.Resend)},
			adminRoute{http.MethodPost, "/admin/subscribers/{id}/resend-invitation", http.HandlerFunc(adminPendingH.ResendInvitation)},
		)
	}
	if adminSuppressionsH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/suppressions", http.HandlerFunc(adminSuppressionsH.List)},
			adminRoute{http.MethodPost, "/admin/suppressions/remove", http.HandlerFunc(adminSuppressionsH.Remove)},
		)
	}
	if adminDeliverabilityH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/deliverability", http.HandlerFunc(adminDeliverabilityH.List)},
			// #0124: "/admin/deliverability/{email}" (GET) and
			// "/admin/deliverability/{email}/reset-streak" (POST) coexist
			// on the same literal-vs-wildcard-vs-deeper-literal footing as
			// "/admin/subscribers/export" and "/admin/subscribers/pending"
			// above — Go 1.22+'s pattern router dispatches by method AND
			// by preferring the more specific pattern, regardless of
			// registration order.
			adminRoute{http.MethodGet, "/admin/deliverability/{email}", http.HandlerFunc(adminDeliverabilityH.Detail)},
			adminRoute{http.MethodPost, "/admin/deliverability/{email}/reset-streak", http.HandlerFunc(adminDeliverabilityH.ResetStreak)},
		)
	}
	if adminCampaignsH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/campaigns", http.HandlerFunc(adminCampaignsH.List)},
			adminRoute{http.MethodPost, "/admin/campaigns", http.HandlerFunc(adminCampaignsH.Create)},
			adminRoute{http.MethodGet, "/admin/campaigns/{id}", http.HandlerFunc(adminCampaignsH.Get)},
			adminRoute{http.MethodPatch, "/admin/campaigns/{id}", http.HandlerFunc(adminCampaignsH.Patch)},
			adminRoute{http.MethodPost, "/admin/campaigns/{id}/send", http.HandlerFunc(adminCampaignsH.Send)},
			adminRoute{http.MethodPost, "/admin/campaigns/{id}/cancel", http.HandlerFunc(adminCampaignsH.Cancel)},
			adminRoute{http.MethodPost, "/admin/campaigns/{id}/resume", http.HandlerFunc(adminCampaignsH.Resume)},
		)
	}
	if adminCampaignAudienceH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/campaigns/{id}/audience", http.HandlerFunc(adminCampaignAudienceH.Preview)},
		)
	}
	if adminCampaignPreviewH != nil {
		routes = append(routes,
			adminRoute{http.MethodPost, "/admin/campaigns/{id}/preview", http.HandlerFunc(adminCampaignPreviewH.Preview)},
			adminRoute{http.MethodPost, "/admin/campaigns/{id}/test", http.HandlerFunc(adminCampaignPreviewH.Test)},
		)
	}
	if adminCampaignPreflightH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/campaigns/{id}/preflight", http.HandlerFunc(adminCampaignPreflightH.Preflight)},
		)
	}
	if adminCampaignStatsH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/campaigns/{id}/stats", http.HandlerFunc(adminCampaignStatsH.Stats)},
		)
	}
	if adminCampaignArchiveH != nil {
		routes = append(routes,
			adminRoute{http.MethodPatch, "/admin/campaigns/{id}/archive", http.HandlerFunc(adminCampaignArchiveH.Patch)},
		)
	}
	if adminCampaignsH != nil && adminCampaignsH.UpcomingEventsHandler() != nil {
		routes = append(routes,
			adminRoute{http.MethodPost, "/admin/campaigns/{id}/upcoming-events", http.HandlerFunc(adminCampaignsH.UpcomingEventsHandler().UpcomingEvents)},
		)
	}
	if adminCampaignsH != nil {
		// #0411: added after the rest of the /admin/campaigns/{id} family
		// above and kept in its own block for diff hygiene. Its position in
		// this list is not load-bearing — registering it earlier does not
		// break any test in this package (verified directly, #0411 review
		// notes) — so this route may be reordered freely if that is ever
		// convenient.
		routes = append(routes,
			adminRoute{http.MethodDelete, "/admin/campaigns/{id}", http.HandlerFunc(adminCampaignsH.Delete)},
		)
	}
	if adminWorkshopsH != nil {
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/workshops", http.HandlerFunc(adminWorkshopsH.List)},
			adminRoute{http.MethodPost, "/admin/workshops", http.HandlerFunc(adminWorkshopsH.Create)},
			adminRoute{http.MethodGet, "/admin/workshops/{id}", http.HandlerFunc(adminWorkshopsH.Get)},
			adminRoute{http.MethodPatch, "/admin/workshops/{id}", http.HandlerFunc(adminWorkshopsH.Patch)},
			adminRoute{http.MethodDelete, "/admin/workshops/{id}", http.HandlerFunc(adminWorkshopsH.Delete)},
			// #0056: the announce-to-list shortcut. Lives on
			// AdminWorkshopsHandler itself (see
			// internal/handlers/admin_workshop_announce.go), so it needs no
			// new parameter here or on mountAndServe -- just this one
			// registration line inside the existing nil guard above.
			adminRoute{http.MethodPost, "/admin/workshops/{id}/announce", http.HandlerFunc(adminWorkshopsH.Announce)},
			// #0136: the server-side body preview, replacing
			// web/src/lib/linkSafety.ts's client-side renderer (renamed from
			// markdown.ts by #0157). Lives on
			// AdminWorkshopsHandler itself, same as Announce above -- no new
			// parameter here or on mountAndServe.
			adminRoute{http.MethodPost, "/admin/workshops/{id}/preview", http.HandlerFunc(adminWorkshopsH.Preview)},
		)
	}
	if adminWorkshopsH != nil && adminWorkshopsH.Cadence() != nil {
		// #0678: event cadence rules and the coverage report, mounted
		// through adminWorkshopsH (SetCadence) like Announce above.
		c := adminWorkshopsH.Cadence()
		routes = append(routes,
			adminRoute{http.MethodGet, "/admin/event-cadence", http.HandlerFunc(c.ListRules)},
			adminRoute{http.MethodPost, "/admin/event-cadence", http.HandlerFunc(c.CreateRule)},
			adminRoute{http.MethodPatch, "/admin/event-cadence/{id}", http.HandlerFunc(c.UpdateRule)},
			adminRoute{http.MethodDelete, "/admin/event-cadence/{id}", http.HandlerFunc(c.DeleteRule)},
			adminRoute{http.MethodGet, "/admin/event-coverage", http.HandlerFunc(c.Coverage)},
		)
	}
	if adminMediaH != nil {
		routes = append(routes,
			// #0433: admin-console image upload, replacing the scp-only
			// workflow docs/media.md still documents as a fallback. Not
			// nested under /admin/workshops -- the upload is not tied to a
			// workshop id (see internal/handlers/admin_media_upload.go's
			// package doc comment on why its audit row has no target).
			adminRoute{http.MethodPost, "/admin/media/upload", http.HandlerFunc(adminMediaH.Upload)},
		)
	}
	if adminDashboardH != nil {
		routes = append(routes,
			// #0061: the /admin landing screen's single data call.
			adminRoute{http.MethodGet, "/admin/overview", http.HandlerFunc(adminDashboardH.Overview)},
		)
	}
	if adminCrtCommandsH != nil {
		routes = append(routes,
			// #0393: the home hero's CRT session, admin-editable.
			adminRoute{http.MethodGet, "/admin/crt-commands", http.HandlerFunc(adminCrtCommandsH.List)},
			adminRoute{http.MethodPost, "/admin/crt-commands", http.HandlerFunc(adminCrtCommandsH.Create)},
			adminRoute{http.MethodPatch, "/admin/crt-commands/{id}", http.HandlerFunc(adminCrtCommandsH.Patch)},
			adminRoute{http.MethodDelete, "/admin/crt-commands/{id}", http.HandlerFunc(adminCrtCommandsH.Delete)},
		)
	}
	if adminOutreachH != nil {
		routes = append(routes,
			// #0544: workshop outreach. The post routes live under
			// /admin/outreach-posts, not /admin/outreach/posts, which would
			// overlap /admin/outreach/{id}/posts and panic the mux.
			adminRoute{http.MethodGet, "/admin/outreach", http.HandlerFunc(adminOutreachH.List)},
			adminRoute{http.MethodGet, "/admin/workshops/{id}/outreach", http.HandlerFunc(adminOutreachH.Get)},
			adminRoute{http.MethodPost, "/admin/workshops/{id}/outreach", http.HandlerFunc(adminOutreachH.Start)},
			adminRoute{http.MethodPost, "/admin/outreach/{id}/posts", http.HandlerFunc(adminOutreachH.CreatePost)},
			adminRoute{http.MethodPatch, "/admin/outreach-posts/{id}", http.HandlerFunc(adminOutreachH.PatchPost)},
			adminRoute{http.MethodPost, "/admin/outreach-posts/{id}/prepare", http.HandlerFunc(adminOutreachH.Prepare)},
			adminRoute{http.MethodPost, "/admin/outreach-posts/{id}/posted", http.HandlerFunc(adminOutreachH.MarkPosted)},
			adminRoute{http.MethodPost, "/admin/outreach-posts/{id}/unmark", http.HandlerFunc(adminOutreachH.UnmarkPosted)},
			adminRoute{http.MethodPost, "/admin/outreach-posts/{id}/takedown", http.HandlerFunc(adminOutreachH.Takedown)},
			adminRoute{http.MethodPost, "/admin/outreach-posts/{id}/send", http.HandlerFunc(adminOutreachH.SendPost)},
			adminRoute{http.MethodDelete, "/admin/outreach-posts/{id}", http.HandlerFunc(adminOutreachH.DeletePost)},
			// #0548: saved flyer locations, under /admin/outreach-locations for
			// the same overlap reason as the post routes above.
			// #0546: click results read from ShortLinks. Hyphenated like the
			// siblings so it never overlaps /admin/outreach/{id}/posts.
			adminRoute{http.MethodGet, "/admin/workshops/{id}/outreach/results", http.HandlerFunc(adminOutreachH.ResultsForWorkshop)},
			// #0568: draft-all, keyed by workshop id.
			// #0592: reset a workshop's outreach while nothing is public.
			adminRoute{http.MethodPost, "/admin/workshops/{id}/outreach/reset", http.HandlerFunc(adminOutreachH.Reset)},
			adminRoute{http.MethodPost, "/admin/workshops/{id}/outreach/draft-all", http.HandlerFunc(adminOutreachH.DraftAll)},
			adminRoute{http.MethodPost, "/admin/workshops/{id}/outreach/hand-links", http.HandlerFunc(adminOutreachH.EnsureHandLinks)},
			// #0758: one listing link per source.
			adminRoute{http.MethodPost, "/admin/workshops/{id}/outreach/listing-links", http.HandlerFunc(adminOutreachH.EnsureListingLink)},
			// #0640: one section scheduled or unscheduled in one call.
			adminRoute{http.MethodPost, "/admin/workshops/{id}/outreach/schedule", http.HandlerFunc(adminOutreachH.ScheduleSection)},
			adminRoute{http.MethodPost, "/admin/workshops/{id}/outreach/unschedule", http.HandlerFunc(adminOutreachH.UnscheduleSection)},
			adminRoute{http.MethodGet, "/admin/outreach-results", http.HandlerFunc(adminOutreachH.ResultsSummary)},
			adminRoute{http.MethodGet, "/admin/outreach-timeline", http.HandlerFunc(adminOutreachH.Timeline)},
			adminRoute{http.MethodGet, "/admin/outreach-luma", http.HandlerFunc(adminOutreachH.Luma)},
			adminRoute{http.MethodGet, "/admin/outreach-locations", http.HandlerFunc(adminOutreachH.ListLocations)},
			adminRoute{http.MethodPost, "/admin/outreach-locations", http.HandlerFunc(adminOutreachH.CreateLocation)},
			adminRoute{http.MethodPatch, "/admin/outreach-locations/{id}", http.HandlerFunc(adminOutreachH.PatchLocation)},
			adminRoute{http.MethodDelete, "/admin/outreach-locations/{id}", http.HandlerFunc(adminOutreachH.DeleteLocation)},
			// #0549: printable flyers. Both prefixes are hyphenated for the
			// same overlap reason as the routes above.
			adminRoute{http.MethodGet, "/admin/outreach-flyers", http.HandlerFunc(adminOutreachH.ListFlyers)},
			adminRoute{http.MethodPost, "/admin/outreach-flyers", http.HandlerFunc(adminOutreachH.CreateFlyer)},
			adminRoute{http.MethodGet, "/admin/outreach-flyers/{id}", http.HandlerFunc(adminOutreachH.GetFlyer)},
			adminRoute{http.MethodPatch, "/admin/outreach-flyers/{id}", http.HandlerFunc(adminOutreachH.PatchFlyer)},
			adminRoute{http.MethodPut, "/admin/outreach-flyers/{id}/locations", http.HandlerFunc(adminOutreachH.PutFlyerLocations)},
			adminRoute{http.MethodDelete, "/admin/outreach-flyers/{id}", http.HandlerFunc(adminOutreachH.DeleteFlyer)},
			adminRoute{http.MethodPost, "/admin/outreach-flyers/{id}/generate", http.HandlerFunc(adminOutreachH.GenerateFlyer)},
			adminRoute{http.MethodGet, "/admin/outreach-flyer-links/{id}/qr.svg", http.HandlerFunc(adminOutreachH.FlyerLinkQR)},
			adminRoute{http.MethodPost, "/admin/outreach-flyer-links/{id}/put-up", http.HandlerFunc(adminOutreachH.PutUpFlyerLink)},
			adminRoute{http.MethodDelete, "/admin/outreach-flyer-links/{id}/put-up", http.HandlerFunc(adminOutreachH.PutUpFlyerLink)},
		)
		if c := adminOutreachH.Connections(); c != nil {
			routes = append(routes,
				// #0564: outreach connection credentials, saved in the database.
				adminRoute{http.MethodGet, "/admin/outreach-connections", http.HandlerFunc(c.Get)},
				adminRoute{http.MethodPatch, "/admin/outreach-connections", http.HandlerFunc(c.Patch)},
				adminRoute{http.MethodPost, "/admin/outreach-connections/shortlinks/test", http.HandlerFunc(c.TestShortLinks)},
				adminRoute{http.MethodPost, "/admin/outreach-connections/bluesky/test", http.HandlerFunc(c.TestBluesky)},
				adminRoute{http.MethodPost, "/admin/outreach-connections/mastodon/test", http.HandlerFunc(c.TestMastodon)},
				adminRoute{http.MethodPost, "/admin/outreach-connections/discord/test", http.HandlerFunc(c.TestDiscord)},
			)
		}
		if g := adminOutreachH.GuidePosts(); g != nil {
			routes = append(routes,
				// #0659: guide posts (topic-guide social posts), hyphenated like Outreach's.
				adminRoute{http.MethodGet, "/admin/guide-posts", http.HandlerFunc(g.List)},
				adminRoute{http.MethodPost, "/admin/guide-posts", http.HandlerFunc(g.Create)},
				adminRoute{http.MethodPost, "/admin/standalone-posts", http.HandlerFunc(g.CreateStandalone)},
				adminRoute{http.MethodPatch, "/admin/guide-posts/{id}", http.HandlerFunc(g.Patch)},
				adminRoute{http.MethodDelete, "/admin/guide-posts/{id}", http.HandlerFunc(g.Delete)},
				adminRoute{http.MethodPost, "/admin/guide-posts/{id}/schedule", http.HandlerFunc(g.Schedule)},
				adminRoute{http.MethodPost, "/admin/guide-posts/{id}/unschedule", http.HandlerFunc(g.Unschedule)},
				adminRoute{http.MethodPost, "/admin/guide-posts/{id}/send", http.HandlerFunc(g.Send)},
				adminRoute{http.MethodPost, "/admin/guide-posts/{id}/again", http.HandlerFunc(g.Again)},
				adminRoute{http.MethodGet, "/admin/guide-posts-overview", http.HandlerFunc(g.Overview)},
			)
		}
	}
	return routes
}

// mountAndServe registers all routes on a new ServeMux and starts listening.
// This is shared between the Postgres and dev paths to avoid code duplication.
// The `db` parameter satisfies handlers.Pinger for GET /health.
// outerMiddleware, when non-nil, wraps the entire mux as the outermost handler.
// serveDevMode always passes DevAutoLogin's result. servePostgres passes
// newDevAdminAutoLogin's result (#0402), which is nil unless an operator has
// explicitly set DEV_ADMIN_LOGIN=true against a loopback BASE_URL — so the
// Postgres path is nil, and the production handler chain unchanged, in every
// other configuration.
// ready, when non-nil, is closed the instant the TCP listener is bound and
// accepting connections — before srv.Serve is even called (#0084). It exists
// for the wiring tests (admin_wiring_test.go and its siblings): they used to
// detect "the server is up" by polling GET /health against a fixed deadline,
// which is a real network+DB round trip and, under heavy concurrent load,
// could itself take longer than that deadline — producing a
// "context deadline exceeded" failure that had nothing to do with what the
// test was actually checking (see issues/0084.md). Closing ready needs no
// network round trip and is not sensitive to machine load, so it removes
// that timing dependency instead of just giving it a bigger number. The
// production path (servePostgres/serveDevMode) always passes nil.
func mountAndServe(
	cfg *config.Config,
	pinger handlers.Pinger,
	authH *handlers.AuthHandler,
	credsH *handlers.CredentialsHandler,
	settingsH *handlers.SettingsHandler,
	adminUsersH *handlers.AdminUsersHandler,
	adminAuditH *handlers.AdminAuditHandler,
	adminInterestsH *handlers.AdminInterestsHandler,
	adminEventTypesH *handlers.AdminEventTypesHandler,
	adminVenuesH *handlers.AdminVenuesHandler,
	adminSubscribersH *handlers.AdminSubscribersHandler,
	adminImportsH *handlers.AdminImportsHandler,
	adminPendingH *handlers.AdminPendingHandler,
	adminSuppressionsH *handlers.AdminSuppressionsHandler,
	adminDeliverabilityH *handlers.AdminDeliverabilityHandler,
	adminCampaignsH *handlers.AdminCampaignsHandler,
	adminCampaignAudienceH *handlers.AdminCampaignAudienceHandler,
	adminCampaignPreviewH *handlers.AdminCampaignPreviewHandler,
	adminCampaignPreflightH *handlers.AdminCampaignPreflightHandler,
	adminCampaignStatsH *handlers.AdminCampaignStatsHandler,
	adminCampaignArchiveH *handlers.AdminCampaignArchiveHandler,
	adminWorkshopsH *handlers.AdminWorkshopsHandler,
	adminMediaH *handlers.AdminMediaHandler,
	adminDashboardH *handlers.AdminDashboardHandler,
	adminVersionH *handlers.AdminVersionHandler,
	adminCrtCommandsH *handlers.AdminCrtCommandsHandler,
	adminOutreachH *handlers.AdminOutreachHandler,
	eventsH *handlers.EventsHandler,
	meH *handlers.MeHandler,
	subscribeH *handlers.SubscribeHandler,
	publicInterestsH *handlers.PublicInterestsHandler,
	preferencesH *handlers.PreferencesHandler,
	confirmH *handlers.ConfirmHandler,
	unsubscribeH *handlers.UnsubscribeHandler,
	publicWorkshopsH *handlers.PublicWorkshopsHandler,
	publicListStatsH *handlers.PublicListStatsHandler,
	publicCrtSessionH *handlers.PublicCrtSessionHandler,
	publicArchiveH *handlers.PublicArchiveHandler,
	sesNotifyH *handlers.SESNotificationsHandler,
	sesInboundH *handlers.SESInboundHandler,
	sendWorker *mailing.Worker,
	outboxWorker *mailing.OutboxWorker,
	outreachPublisher *outreach.Publisher,
	feedSource handlers.PublicFeedSource,
	site *seo.Site,
	requireSession func(http.Handler) http.Handler,
	requireAdmin func(http.Handler) http.Handler,
	outerMiddleware func(http.Handler) http.Handler,
	ready chan<- struct{},
) error {
	// Per-IP rate limiters for the abuse-prone public auth endpoints.
	// Burst equals the per-window allowance so a fresh IP gets its full
	// quota immediately, then refills at the sustained rate.
	registerLimiter := middleware.NewRateLimiter(rate.Every(time.Hour/3), 3)  // 3 / hour / IP
	loginLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/10), 10) // 10 / minute / IP
	recoverLimiter := middleware.NewRateLimiter(rate.Every(time.Hour/3), 3)   // 3 / hour / IP
	// #0026: "Per-IP token-bucket rate limit (5/min, burst 3)" verbatim.
	subscribeLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/5), 3)

	mux := http.NewServeMux()
	mux.Handle("GET /health", handlers.NewHealthHandler(pinger))
	mux.Handle("GET /api/version", handlers.NewVersionHandler(version, commitHash))

	mux.Handle("POST /auth/register/start", registerLimiter.Middleware(http.HandlerFunc(authH.RegisterStart)))
	mux.HandleFunc("GET /auth/register/verify", authH.RegisterVerify)
	mux.HandleFunc("POST /auth/register/finish", authH.RegisterFinish)
	// The PRD lists login/start as the rate-limited login endpoint; it is
	// registered here as GET, so the 10/min limiter is attached to that route.
	mux.Handle("GET /auth/login/start", loginLimiter.Middleware(http.HandlerFunc(authH.LoginStart)))
	mux.HandleFunc("POST /auth/login/finish", authH.LoginFinish)
	mux.HandleFunc("POST /auth/logout", authH.Logout)
	// "Sign out everywhere" — session-guarded: revokes every session for the
	// authenticated account (including this one), never touches
	// passkey_credentials or users. Complements DELETE /account/credentials/{id},
	// the credential-level lever.
	mux.Handle("POST /auth/logout/all", requireSession(http.HandlerFunc(authH.LogoutAll)))
	mux.Handle("POST /auth/recover", recoverLimiter.Middleware(http.HandlerFunc(authH.RecoverStart)))
	mux.HandleFunc("GET /auth/recover/verify", authH.RecoverVerify)
	mux.HandleFunc("POST /auth/recover/finish", authH.RecoverFinish)

	// Passkey credential management — authenticated, operates only on the
	// caller's own credentials.
	mux.Handle("GET /account/credentials", requireSession(http.HandlerFunc(credsH.List)))
	mux.Handle("PATCH /account/credentials/{id}", requireSession(http.HandlerFunc(credsH.Rename)))
	mux.Handle("DELETE /account/credentials/{id}", requireSession(http.HandlerFunc(credsH.Revoke)))

	// Admin-only routes: runtime settings (read all / update one — the
	// registration gate `registrations_enabled` is read fresh from the DB on
	// each POST /auth/register/start, so a PATCH here takes effect
	// immediately), user management (list, detail + passkey counts,
	// deactivate/reactivate — audits account.deactivated/reactivated), the
	// append-only audit log (paginated via ?page=&per_page=, optional
	// ?user_id= filter), and the interest taxonomy CRUD (#0024, PRD
	// §5.2/§6.1: list with a per-interest subscriber count, create, update —
	// slug is immutable through this route — and a hard-delete refused
	// whenever any subscriber is associated).
	//
	// #0024's review bounced a version of this code that registered these
	// one `mux.Handle` call at a time: the wiring test that proves every
	// admin route is actually behind RequireAdmin only drove GET requests,
	// so a POST/PATCH/DELETE route missing the guard would ship with a green
	// suite. adminRoutes below is now the single source of truth for which
	// admin routes exist and what method each uses — this loop registers
	// every one of them behind requireAdmin, and
	// TestMountAndServe_AdminRoutesRequireSessionAndAdmin
	// (admin_wiring_test.go) calls this exact function to enumerate the same
	// list for its authorization proof. A route added to adminRoutes is
	// therefore covered by that test automatically; a route added by editing
	// mountAndServe directly (bypassing adminRoutes) is the mistake this
	// structure is meant to make hard to make.
	for _, r := range adminRoutes(settingsH, adminUsersH, adminAuditH, adminInterestsH, adminEventTypesH, adminVenuesH, adminSubscribersH, adminImportsH, adminPendingH, adminSuppressionsH, adminDeliverabilityH, adminCampaignsH, adminCampaignAudienceH, adminCampaignPreviewH, adminCampaignPreflightH, adminCampaignStatsH, adminCampaignArchiveH, adminWorkshopsH, adminMediaH, adminDashboardH, adminVersionH, adminCrtCommandsH, adminOutreachH) {
		mux.Handle(r.method+" "+r.path, requireAdmin(r.handler))
	}

	// Token-authenticated /api/v1/ (#0652, #0675): one router built from the
	// operation registry; no session cookie is ever read there. #0674: one
	// per-token limiter, apiTokenLimiter, gives each key one budget across
	// every v1 route (and #0679's /admin/mcp shares it).
	if t := settingsH.APITokens(); t != nil && t.V1() != nil {
		apiTokenLimiter := middleware.NewAPITokenRateLimiter()
		// #0683: one per-IP failed-authentication limiter, shared by both.
		authFailLimiter := middleware.NewAPIAuthFailureLimiter()
		// #0705: the media upload route authenticates with its single-use
		// ticket, not an API key, so it sits outside the registry.
		if m := t.MediaUpload(); m != nil {
			mux.Handle(handlers.MediaUploadPattern, m.UploadHandler(authFailLimiter))
		}
		api.Mount(mux, api.NewHTTPRouter(t.V1(), api.RouterDeps{Resolver: t.Resolver(), Limiter: apiTokenLimiter, AuthFailLimiter: authFailLimiter, BaseURL: cfg.BaseURL}))
		// MCP (#0679, at /admin/mcp since #0728): Streamable HTTP, stateless JSON, over the same
		// registry and the same per-key limiter as /api/v1/. Bearer only;
		// no session cookie is read.
		mcpserver.Mount(mux, mcpserver.NewHandler(mcpserver.Deps{Registry: t.V1(), Resolver: t.Resolver(), Limiter: apiTokenLimiter, AuthFailLimiter: authFailLimiter, Logger: slog.Default().With("component", "mcp")}))
	}

	// Current user profile — behind RequireSession; returns the caller's
	// {id, email, is_admin} for the SPA to gate the admin view.
	mux.Handle("GET /api/me", requireSession(http.HandlerFunc(meH.Me)))

	// SSE stream (#0048, PRD §8) — behind requireAdmin (session + is_admin),
	// not just requireSession: its one real consumer, live campaign send
	// progress, is admin data (AGENTS.md §9's "admin data" framing), and
	// EventSource cannot set a custom Authorization header, so the existing
	// session COOKIE is what carries auth here — requireAdmin composes
	// RequireSession then RequireAdmin over that same cookie, exactly as it
	// does for every /admin/* route, so no separate auth mechanism is
	// needed for a stream a plain <script> tag can't attach a header to.
	//
	// Deliberately NOT registered through adminRoutes()/the admin loop
	// below, even though it is now admin-gated: adminRoutes and
	// TestAdminRoutesRegisteredOnlyViaTable (admin_routes_ast_test.go) are
	// scoped to /admin/*, on purpose (see that test's own doc comment) —
	// every /api/* route, including this one, carries its own guard
	// written directly at its mux.Handle call site instead, and
	// events_wiring_test.go proves this one requires session+admin at the
	// real mux (401/403/200), mirroring TestMountAndServe_
	// AdminRoutesRequireSessionAndAdmin's own proof shape for the table.
	mux.Handle("GET /api/events", requireAdmin(http.HandlerFunc(eventsH.Stream)))

	// Mailing-list signup (#0026) — public, unauthenticated, double opt-in.
	// Rate-limited per PRD §6.3's stated 5/min-burst-3, matching every other
	// public rate-limited endpoint's construction above. subscribeH is nil
	// in dev mode (STORAGE=json — see serveDevMode's comment) since
	// internal/devstore has no subscriber/interest backing yet; the route is
	// only registered when a real handler is wired, so dev mode boots and
	// serves everything else unaffected.
	if subscribeH != nil {
		mux.Handle("POST /api/subscribe", subscribeLimiter.Middleware(http.HandlerFunc(subscribeH.Subscribe)))
	}

	// Public interest taxonomy (#0029) — no auth, no rate limit: a read-only
	// GET over a taxonomy capped at a handful of admin-created rows, the
	// same trust level as GET /sitemap.xml below.
	if publicInterestsH != nil {
		mux.Handle("GET /api/interests", http.HandlerFunc(publicInterestsH.List))
	}

	// Public workshop read routes (#0051, PRD §6.2/§7.3/§8) — no auth, no
	// rate limit, same trust level as the interests read above: a read-only
	// GET filtered to already-published (or, for the detail route,
	// published/canceled) rows. publicWorkshopsH is nil in dev mode
	// (STORAGE=json — internal/devstore has no workshops-table backing yet,
	// see serveDevMode's comment).
	if publicWorkshopsH != nil {
		mux.Handle("GET /api/workshops", http.HandlerFunc(publicWorkshopsH.List))
		mux.Handle("GET /events.ics", publicWorkshopsH.CalendarHandler(cfg.BaseURL)) // #0732: upcoming events as iCalendar
		// #0274: aggregate mailing-list counts for the home page's live CRT.
		// Public because it exposes no PII -- two integers, no addresses, no
		// ids. `pending` is bucketed and the response cached; see the
		// handler's doc comment for why that is the uniform-202 oracle
		// mitigation rather than mere politeness.
	}
	if publicListStatsH != nil {
		mux.Handle("GET /api/list-stats", http.HandlerFunc(publicListStatsH.Stats))
		mux.Handle("GET /api/workshops/{slug}", http.HandlerFunc(publicWorkshopsH.GetBySlug))
	}

	// CRT session commands (#0393) — public, unauthenticated, same trust
	// level as list-stats above: the ordered, active-only rows the home
	// page's live CRT screen types out. publicCrtSessionH is nil in dev
	// mode (STORAGE=json — internal/devstore has no crt_commands-table
	// backing, see serveDevMode's comment); the SPA falls back to the
	// compiled-in CRT_SESSION constant (web/src/lib/crtScreen.ts) whenever
	// this route is absent or answers a non-OK status.
	if publicCrtSessionH != nil {
		mux.Handle("GET /api/crt-session", http.HandlerFunc(publicCrtSessionH.List))
	}

	// Public campaign archive read routes (#0123, PRD §6.8) — no auth, no
	// rate limit, same trust level as the workshop reads above: every SENT
	// campaign is a permanent public web page. publicArchiveH is nil in dev
	// mode (STORAGE=json — internal/devstore has no email_campaigns-table
	// backing).
	if publicArchiveH != nil {
		mux.Handle("GET /api/archive", http.HandlerFunc(publicArchiveH.List))
		mux.Handle("GET /api/archive/{slug}", http.HandlerFunc(publicArchiveH.GetBySlug))
	}

	// #0729: the public, read-only MCP server at /mcp. Its own registry and its
	// own *mcp.Server: nothing here is shared with the admin /admin/mcp above,
	// and no Authorization header is read. Mounted only when both public
	// stores exist (never under STORAGE=json).
	if publicWorkshopsH != nil && publicArchiveH != nil {
		publicReg := handlers.BuildPublicRegistry(handlers.PublicDeps{Workshops: publicWorkshopsH, Archive: publicArchiveH, About: seo.About, Feed: feedSource, BaseURL: cfg.BaseURL, Version: version})
		publicReg.SetLogger(slog.Default().With("component", "public-api"))
		// #0730: a publish or edit clears the list cache with the site's own caches.
		site.OnInvalidate(publicReg.Invalidate)
		// #0730: one per-IP budget for the whole public surface (/mcp and
		// /api/public/v1/), separate from every admin limiter.
		publicLimiter := publicapi.NewLimiter()
		publicmcp.Mount(mux, publicmcp.NewHandler(publicReg, slog.Default().With("component", "public-mcp"), publicLimiter))
		// #0734: the same registry as REST, GET-only, CORS *, no auth.
		publicapi.Mount(mux, publicapi.NewHTTPRouter(publicReg, cfg.BaseURL, publicLimiter))
		publicmcp.MountDiscovery(mux, publicReg, cfg.BaseURL)                          // #0731: server card + AI catalog
		mux.Handle("GET "+seo.LLMsTxtPath, seo.LLMsTxtHandler(cfg.BaseURL, publicReg)) // #0757
	}

	// Preference center (#0031) and confirmation (#0030) — public,
	// unauthenticated, token-gated by the secret in the request itself
	// rather than a session. Rate-limited at the same scale as
	// subscribeLimiter above: these accept a caller-supplied token and,
	// while a 32-byte random value isn't brute-forceable at any rate this
	// limiter would need to stop, matching the existing public-endpoint
	// convention costs nothing and blunts naive scripted retries.
	preferencesLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/10), 5)
	if preferencesH != nil {
		mux.Handle("GET /api/preferences", preferencesLimiter.Middleware(http.HandlerFunc(preferencesH.Get)))
		mux.Handle("PATCH /api/preferences", preferencesLimiter.Middleware(http.HandlerFunc(preferencesH.Patch)))
	}
	confirmLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/5), 3)
	if confirmH != nil {
		mux.Handle("POST /api/subscribe/confirm", confirmLimiter.Middleware(http.HandlerFunc(confirmH.Confirm)))
	}

	// One-click unsubscribe (#0034, PRD §6.5 path 1, RFC 8058) — public,
	// unauthenticated, no CSRF (see unsubscribe.go's package doc comment for
	// why).
	//
	// #0103: POST /api/unsubscribe carries NO rate limiter at all — this is
	// the one status code PRD §6.5 says is worse than useless here ("a
	// provider seeing errors on the unsubscribe endpoint downgrades sender
	// reputation"), and RateLimiter.Middleware's refusal path answers 429,
	// not the handler's neutral 200. Gmail's and Yahoo's one-click infra
	// buckets essentially all of a domain's unsubscribe traffic onto a small
	// set of shared egress IPs (per #0077's X-Forwarded-For trust model), so
	// a per-IP limiter here doesn't throttle one abusive caller — it
	// eventually 429s a real subscriber's unsubscribe request because OTHER
	// people's one-click hits already spent that IP's bucket. Between "drop
	// the limiter" and "make the refusal path answer the same neutral 200
	// instead," dropping it is simpler and the same neutral response is
	// already every OTHER path's guarantee, not a new invariant to maintain
	// here.
	//
	// Is unlimited POST /api/unsubscribe a real DoS surface? No case is
	// made: Post does exactly one indexed SELECT on a random 32-byte token
	// (subscribers.Store.FindByManageToken, a btree lookup on manage_token,
	// which is UNIQUE per migrations/000010) and, on a miss — the outcome
	// for any request that isn't a legitimate footer/header link — nothing
	// else at all. That is cheaper than GET /api/interests or GET
	// /sitemap.xml below, neither of which is rate-limited either.
	//
	// GET /api/unsubscribe keeps unsubscribeLimiter (an ordinary,
	// 429-capable per-IP limiter). That is a deliberate, different choice
	// from POST: GET never touches the store (see unsubscribe.go) and
	// exists only to redirect a click or a scanner's prefetch to the SPA's
	// /unsubscribe view, so a 429 there just means the prefetch doesn't
	// happen — harmless, unlike a 429 on the actual RFC 8058 action.
	unsubscribeLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/10), 5)
	if unsubscribeH != nil {
		mux.Handle("GET /api/unsubscribe", unsubscribeLimiter.Middleware(http.HandlerFunc(unsubscribeH.Get)))
		mux.Handle("POST /api/unsubscribe", http.HandlerFunc(unsubscribeH.Post))
	}

	// SES bounce/complaint event ingestion (#0038, PRD §6.7) — an SNS HTTPS
	// subscription endpoint, public by design. It carries NEITHER
	// requireSession/requireAdmin NOR a rate limiter, both deliberately:
	//
	//   - No session guard: SNS posts with no bearer credential of any
	//     kind — the signature internal/sesnotify.Verifier checks (plus its
	//     TopicArn allowlist) IS the authentication. Wrapping this in
	//     requireSession/requireAdmin would 403 every legitimate SNS
	//     delivery, and SNS backs off and eventually disables the
	//     subscription after enough failures — bounces and complaints stop
	//     arriving and nothing surfaces an error.
	//   - No rate limiter: every other public route above has one, but a
	//     single campaign send can produce thousands of bounce/complaint/
	//     delivery events in a burst, from many different SNS source IPs. A
	//     per-IP token bucket here would reject exactly the traffic this
	//     endpoint exists to receive. Cost is bounded instead by
	//     http.MaxBytesReader (512 KiB, ses_notifications.go) and by
	//     sesnotify.Verifier's certificate cache — the absence of a limiter
	//     here is deliberate, not an oversight.
	//
	// sesNotifyH is nil in dev mode (STORAGE=json — internal/devstore has no
	// email_events/subscribers/suppressions backing); the route is only
	// registered when a real handler is wired, matching every other
	// nil-guarded route above.
	if sesNotifyH != nil {
		mux.Handle("POST /api/ses/notifications", http.HandlerFunc(sesNotifyH.Notify))
	}

	// Inbound mailto: unsubscribe (#0058, PRD §6.5 path 3) — a SECOND SNS
	// HTTPS subscription endpoint, over the opencircuit-inbound-mail topic
	// rather than opencircuit-ses-events. Same unguarded, unrate-limited
	// shape as /api/ses/notifications immediately above and for the
	// identical reasons: #0037's signature verification (against THIS
	// topic's own allowlisted ARN) is the authentication, and a burst of
	// inbound mail must not be rejected by a per-IP limiter tuned for
	// ordinary public traffic. sesInboundH is nil in dev mode (STORAGE=json
	// — internal/devstore has no subscribers-table backing); the route is
	// only registered when a real handler is wired.
	if sesInboundH != nil {
		mux.Handle("POST /api/ses/inbound", http.HandlerFunc(sesInboundH.Notify))
	}

	// SEO: server-injected per-route meta tags (#0019) and generated
	// sitemap.xml / robots.txt (#0020). site is built by buildSEOSite in
	// servePostgres/serveDevMode (not here) and passed in, deliberately: on
	// the Postgres path it is the SAME *seo.Site instance already handed to
	// AdminWorkshopsHandler as its cache invalidator (#0054, carried in
	// from #0051's review Ruling 1), so a workshop mutation and the
	// GET /events/{slug} / GET /sitemap.xml routes mounted below read
	// from one shared cache rather than two independently-constructed ones.
	// On the dev-mode path (STORAGE=json) its WorkshopSource is nil --
	// /events/{slug} and the sitemap's workshop portion fall back to
	// their documented generic defaults (seo.WorkshopSource's doc comment).
	mux.Handle("GET /sitemap.xml", site.SitemapHandler())
	mux.Handle("GET /robots.txt", site.RobotsHandler())
	// #0711: the preview meta the server renders for a path, so the SPA can
	// refresh its head on client-side navigation. Public and read-only, with
	// the same trust level as the HTML it describes.
	mux.Handle("GET /api/page-meta", site.PageMetaHandler())

	// The newsletter archive's Atom feed (#0531) -- own, more specific
	// pattern, resolved ahead of the "GET /" SPA catch-all (and not matched
	// by archiveDetailPattern, which stops at one segment). Feeds off the
	// same ArchiveSource as the sitemap, and Site.Invalidate drops a
	// withheld campaign from it the same way.
	mux.Handle("GET /archive/feed.xml", site.FeedHandler())
	// The posts feed (#0749): Atom over every sent social post. Unconditional,
	// like the archive feed; under STORAGE=json the source is nil and it
	// serves a valid empty feed.
	mux.Handle("GET /feed.xml", site.PostsFeedHandler())

	// Svelte SPA — built here, registered LAST below as the catch-all. Under the Go 1.22 mux this
	// "GET /" pattern is the least specific, so every explicit route above wins
	// over it. It serves hashed assets from the embedded web/dist directly and
	// falls back to index.html for any other path, so SPA deep links survive a
	// hard refresh. site.Middleware wraps it to rewrite index.html responses
	// with the per-path meta tags, preserving whichever status code
	// (200 known route / 404 miss, #0022) the SPA handler chose.
	//
	// #0522 wires the two public read handlers in as deep-link status
	// resolvers, so GET /archive/{slug} and GET /events/{slug} answer with
	// the SAME status their JSON APIs answer with (410 withheld / 404
	// unknown-draft-unsent / 200 published) instead of a soft-404 200. Both
	// handlers are nil in dev mode (STORAGE=json has no workshops- or
	// email_campaigns-table backing), and a nil handler is never passed — a
	// typed-nil interface would satisfy SPADeepLinkStatus and panic on its
	// nil store, so the resolvers are collected conditionally.
	var spaResolvers []handlers.SPADeepLinkStatus
	if publicArchiveH != nil {
		spaResolvers = append(spaResolvers, publicArchiveH)
	}
	if publicWorkshopsH != nil {
		spaResolvers = append(spaResolvers, publicWorkshopsH)
	}
	spa := site.Middleware(handlers.NewSPAHandler(web.DistFS(), spaResolvers...))

	// Per-workshop Open Graph card (#0273) -- an explicit, more specific
	// pattern than the "GET /" SPA catch-all below, so Go 1.22's ServeMux
	// resolves it first without any change to
	// internal/handlers/routes.go's workshopDetailPattern (which does not
	// match a path with a second segment). See Site.WorkshopCardHandler's
	// doc comment (internal/seo/site.go) for the 404-vs-fallback rules.
	mux.Handle("GET /events/{slug}/og.png", site.WorkshopCardHandler())
	// #0614: posts already published carry the old card URL, so it keeps
	// serving through the same handler rather than redirecting. The other old
	// /workshops paths are permanent redirects, so old links keep working.
	mux.Handle("GET /workshops/{slug}/og.png", site.WorkshopCardHandler())
	// #0656: a student workshop guide slug at /workshops/{slug} is served by
	// the SPA handler instead of redirecting (see MountLegacyWorkshopRedirects).
	handlers.MountLegacyWorkshopRedirects(mux, spa)
	// #0735: /agents 301s to the MCP docs page.
	handlers.MountDocsRedirects(mux)

	// Per-guide Open Graph card (#0656, Decision 3 in issues/0656.md): every
	// guide's card lives under /guides/{slug}/og.png, including the workshop
	// guide's, because /workshops/{slug}/og.png above still renders the
	// production event of the same slug for posts that already carry it.
	mux.Handle("GET /guides/{slug}/og.png", site.GuideCardHandler())
	// #0710: the /guides card image, a small JPEG of the og.png bytes above.
	mux.Handle("GET /guides/{slug}/thumb.jpg", site.GuideThumbHandler())

	// Per-newsletter Open Graph card (#0532) -- the archive twin of the
	// route above, sharing its rendering, cache, and invalidation. The
	// same second-segment reasoning applies to archiveDetailPattern.
	mux.Handle("GET /archive/{slug}/og.png", site.ArchiveCardHandler())

	// The SPA handler is built above (spa) so the student workshop guide
	// shares its meta injection and 200/404 logic.
	mux.Handle("GET /", spa)

	addr := fmt.Sprintf("127.0.0.1:%d", cfg.Port)

	// Wrap the whole mux with the API noindex header (#0518) before the outer
	// middleware, so it applies unconditionally on every path -- dev
	// auto-login and production alike -- rather than depending on which
	// outer middleware, if any, happens to be present. Compress (#0716)
	// gzips text responses outside it; SPAHandler's precompressed assets
	// already carry Content-Encoding and pass through.
	var handler http.Handler = middleware.Compress(seo.NoIndexAPIMiddleware(mux))

	// Apply the outer middleware (dev auto-login) when provided. This must never
	// be non-nil on the production path — servePostgres always passes nil.
	if outerMiddleware != nil {
		handler = outerMiddleware(handler)
	}

	// #0536: track every connection the server reports as not-yet-idle, so
	// a shutdown that outlives its budget can name what it was waiting on
	// instead of returning a bare expired deadline. Wired into the server
	// below as ConnState — purely observational, no behavioral effect.
	activeConns := newActiveConnSet()

	srv := &http.Server{Addr: addr, Handler: handler, ConnState: activeConns.track}

	// #0084: bind the listener synchronously (net.Listen) instead of letting
	// http.ListenAndServe do it inside the goroutine below. This gives a bind
	// failure (e.g. the port already in use) a direct return instead of a
	// goroutine hop through errCh, and lets `ready` (see mountAndServe's doc
	// comment above) be closed the instant the socket is bound and able to
	// accept connections — before srv.Serve is even called.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Printf("opencircuit %s listening on %s", version, addr)
	if ready != nil {
		close(ready)
	}

	// Start the send worker (#0045), if one was constructed. Its own ctx is
	// deliberately NOT the shutdown context below (see worker.go's package
	// doc comment) — SIGTERM reaches it only through sendWorker.Stop, the
	// first step of the shutdown sequence, never through cancelling this
	// context.
	if sendWorker != nil {
		go sendWorker.Run(context.Background())
	}
	// Outbox worker (#0126): same shape as sendWorker above — its own ctx,
	// stopped by signal through outboxWorker.Stop, never by cancelling
	// this context.
	if outboxWorker != nil {
		go outboxWorker.Run(context.Background())
	}
	// Outreach publisher (#0545): same shape — its own ctx, stopped by signal
	// through outreachPublisher.Stop, never by cancelling this context.
	if outreachPublisher != nil {
		go outreachPublisher.Run(context.Background())
	}

	// Graceful shutdown (#0081): before this, mountAndServe ended in a bare
	// http.ListenAndServe with no signal.Notify anywhere in the repo, so an
	// unhandled SIGTERM (every deploy, every systemd restart) terminated the
	// process mid-request and mid-send with no chance for any cleanup to
	// run. Reproduced consequence: a subscribe request's confirmation email
	// send, queued on subscribeH's async worker pool (#0026), could be
	// interrupted after its cooldown claim was taken but before the send
	// (or its compensating release) ever completed — stamping
	// confirm_sent_at, sending nothing, and silencing that visitor's retry
	// for subscribeResendCooldown (1 hour). See issues/0081.md's
	// ## Root cause for the reproduced before/after state.
	//
	// sigCh is buffered (size 1, standard signal.Notify idiom) so a signal
	// arriving before the select below is ready is never dropped.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	// signal.Stop releases sigCh's registration on every return path
	// (including the errCh branch below). Without this, a test binary that
	// calls mountAndServe and never receives a signal (the three existing
	// mountAndServe-based wiring tests) leaves a permanent SIGINT/SIGTERM
	// registration on a channel nobody ever reads again, which makes the
	// process SWALLOW both signals from then on — a Ctrl-C on a hung
	// `go test ./cmd/opencircuit/...` orphans the test binary still holding
	// testdb's advisory lock, blocking every other package's DB tests until
	// it's killed by hand.
	defer signal.Stop(sigCh)

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()

	select {
	case err := <-errCh:
		// The listener failed to start (e.g. the port is already in use) —
		// nothing was ever serving, so there is nothing to shut down.
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err

	case sig := <-sigCh:
		log.Printf("opencircuit: received %s, shutting down gracefully", sig)

		// worker.Stop runs FIRST, on its own independent budget
		// (workerCloseTimeout), per #0087's rule that these shutdown
		// budgets are never shared and #0045's plan §1: it is the only
		// step whose work is unbounded in principle (a large campaign's
		// drain) and the only one that can be told to stop cheaply —
		// Stop closes an internal channel that Run checks BETWEEN
		// messages and between batches, never during one, so a SIGTERM
		// here cannot leave a message accepted by SES and unrecorded in
		// Postgres (see worker.go's package doc comment). sendWorker is
		// nil under STORAGE=json, MAILER_NOOP=true, or
		// SEND_WORKER_ENABLED=false.
		if sendWorker != nil {
			workerStopCtx, workerStopCancel := context.WithTimeout(context.Background(), workerCloseTimeout)
			if err := sendWorker.Stop(workerStopCtx); err != nil {
				log.Printf("opencircuit: send worker stop: %v", err)
			}
			workerStopCancel()
		}
		// outboxWorker.Stop runs alongside sendWorker.Stop above, on its own
		// independent budget (outboxWorkerCloseTimeout) — same reasoning:
		// it releases any claimed-but-unsent outbound_queue row back to
		// 'queued' before returning (see OutboxWorker.Stop's doc comment),
		// so a restart picks it up immediately rather than waiting out
		// outboxOrphanStaleAfter.
		if outboxWorker != nil {
			outboxStopCtx, outboxStopCancel := context.WithTimeout(context.Background(), outboxWorkerCloseTimeout)
			if err := outboxWorker.Stop(outboxStopCtx); err != nil {
				log.Printf("opencircuit: outbox worker stop: %v", err)
			}
			outboxStopCancel()
		}
		// outreachPublisher.Stop, on its own independent budget like the
		// workers above: it lets the row mid-send finish; a row it cannot
		// finish is returned to the queue by the next orphan sweep.
		if outreachPublisher != nil {
			pubStopCtx, pubStopCancel := context.WithTimeout(context.Background(), outreachPublisherCloseTimeout)
			if err := outreachPublisher.Stop(pubStopCtx); err != nil {
				log.Printf("opencircuit: outreach publisher stop: %v", err)
			}
			pubStopCancel()
		}

		// shutdownServerTimeout and subscribeCloseTimeout each bound ONE
		// step below, on their OWN independent context — not one shared
		// budget for both (#0087; before this they shared a single ctx,
		// see git history for the previous shape). http.Server.Shutdown
		// does not cancel in-flight request contexts, and GET /api/events
		// (internal/handlers/events.go, mounted above at "GET /api/events")
		// returns only on client disconnect — so a single open SSE stream
		// (one admin dashboard tab) can hold srv.Shutdown open for its
		// ENTIRE budget. Under the old shared-context shape that meant
		// subscribeH.Close received whatever was left, which could be
		// nothing: reproduced with a 2s shared budget, Shutdown returned
		// after 2.00s with context.DeadlineExceeded, leaving Close 0s — its
		// claim-release work was started (sendCancel/close(sendQueue) run
		// unconditionally, before any ctx is even consulted) but Close
		// itself returned immediately without waiting for it to finish,
		// which matters because that work can still be running when the
		// process exits (see subscribeCloseTimeout's own doc comment on the
		// detached-release-context risk that follows from this). Splitting
		// the budget means an open SSE stream can still cost Shutdown its
		// own budget — the same, lesser consequence #0081's review already
		// accepted for the OLD Close-first ordering (a dropped SSE
		// connection, which EventSource reconnects automatically) — but it
		// can no longer reach into Close's.
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownServerTimeout)
		defer shutdownCancel()

		// srv.Shutdown runs FIRST, matching Close's own doc comment
		// (subscribe.go): once Shutdown returns nil, it is guaranteed that
		// no request goroutine can still be inside enqueueSend — every
		// in-flight handler, including Subscribe, has already returned. If
		// Shutdown instead returns DeadlineExceeded (its own ctx bound hit
		// with a handler — e.g. an open SSE stream — still running), that
		// guarantee does NOT hold: a handler may still be executing
		// concurrently with the Close call below. This is harmless only
		// because enqueueSend's closeMu-guarded check still refuses a send
		// after closed flips true, and Close holds that same lock while
		// setting closed=true — the two can safely overlap. Calling Close
		// first (the order this file used before #0081's review) merely
		// widened that already-safe overlap window; it did not introduce a
		// new one. See enqueueSend's own comment for why the ordering
		// between closeMu.Lock and sendWG.Add/Wait, not the ordering of
		// these two top-level calls, is what actually makes the WaitGroup
		// misuse #0081 reproduced impossible.
		shutdownErr := srv.Shutdown(shutdownCtx)

		// #0536: when Shutdown hits its budget, the bare
		// context.DeadlineExceeded it returns says nothing about WHAT was
		// still holding connections open — the silent-decline shape #0470
		// warns about. Read the connection tracker captured at that moment
		// and make both the log line and the returned error name what was
		// still active: an open GET /api/events stream produces exactly
		// this and is benign (the SSE client reconnects), while any other
		// state — e.g. a half-open connection that never finished sending a
		// request — is worth an operator's attention. #0596: a "new"
		// connection is the one ambiguous state. net/http's Shutdown counts
		// a connection with no request read yet as busy until it is ~5s
		// old, which collides with the 5s budget, and a client's spare
		// pre-dialed connection (Go's own http.Transport dialing a second
		// connection that loses the race to an idle one, or a browser
		// preconnect when a browser talks to this listener directly, as in
		// dev --built) parks there without ever sending a byte. Production
		// is fronted by Apache, whose mod_proxy dials the backend only to
		// send a request, so a browser preconnect ends at Apache and a
		// "new" entry there is rarer than in tests. The log
		// line says so, so a "new" entry is not read as a hang. Only the
		// deadline case is annotated; Shutdown can also return a
		// listener-close error on its fast path, and wrapping that would
		// misattribute it.
		//
		// #0598: when every connection still recorded is "new", there is
		// nothing to drain: no request was ever read from any of them, so
		// closing them aborts no work. Shutdown only waited because of the
		// ~5s StateNew rule above. Close the server (which closes those
		// connections) and report a clean stop instead of a spurious
		// FAILURE. Any non-new connection (active, hijacked) takes the
		// unchanged error path below.
		if shutdownErr != nil && errors.Is(shutdownErr, context.DeadlineExceeded) && activeConns.allNew() {
			log.Printf("opencircuit: srv.Shutdown reached its %s budget holding only never-used (new) connections; closing them", shutdownServerTimeout)
			_ = srv.Close()
			shutdownErr = nil
		}
		if shutdownErr != nil && errors.Is(shutdownErr, context.DeadlineExceeded) {
			stillActive := activeConns.describe()
			log.Printf("opencircuit: srv.Shutdown did not finish within %s: %v — "+
				"connections still active at expiry: %s (a long-lived GET /api/events stream produces exactly this and is benign; "+
				"a \"new\" connection has had no request read yet and is held busy for ~5s by net/http, which an unused "+
				"pre-dialed client connection also produces; any other shape is worth investigating)",
				shutdownServerTimeout, shutdownErr, stillActive)
			shutdownErr = fmt.Errorf("opencircuit: graceful shutdown incomplete after %s: %w — "+
				"connections still active at expiry: %s",
				shutdownServerTimeout, shutdownErr, stillActive)
		}

		// subscribeH may be nil in dev mode (STORAGE=json — see
		// serveDevMode's comment on the call site). Its own, independent
		// context (see shutdownServerTimeout's doc comment above for why)
		// means a Shutdown that consumed its entire budget above — e.g. the
		// open-SSE-stream scenario — has no effect on how much time Close
		// gets here.
		if subscribeH != nil {
			closeCtx, closeCancel := context.WithTimeout(context.Background(), subscribeCloseTimeout)
			defer closeCancel()
			if err := subscribeH.Close(closeCtx); err != nil {
				log.Printf("opencircuit: subscribe handler close: %v", err)
			}
		}

		return shutdownErr
	}
}

// shutdownServerTimeout bounds srv.Shutdown ALONE (#0087 — it used to share
// a single budget with subscribeCloseTimeout below; see the shutdown
// sequence's own comment for why that was wrong and what it cost). Ordinary
// requests never block on a network call, so in steady state this returns
// in well under a second; the only thing that can hold it open for its full
// budget is a long-lived GET /api/events stream, since Shutdown does not
// cancel in-flight request contexts. That is exactly the scenario this
// bound exists to cap, rather than let it also eat into
// subscribeCloseTimeout's budget.
//
// var, not const: cmd/opencircuit's shutdown-budget wiring test overrides
// this (and subscribeCloseTimeout) to exercise both the short-Shutdown-
// budget and the split-vs-shared-context behavior deterministically,
// without waiting out the real production value.
var shutdownServerTimeout = 5 * time.Second

// subscribeCloseTimeout bounds subscribeH.Close ALONE (#0087), independent
// of shutdownServerTimeout above. Sized larger than shutdownServerTimeout
// deliberately: Close's job — cancelling sendCtx and waiting for every
// queued/in-flight send's claim to actually finish being released — is the
// step whose starvation has the worse consequence (issues/0087.md's "Why
// starving Close is worse than starving Shutdown": a stranded confirmation
// claim silences a visitor's retry for up to subscribeResendCooldown, an
// hour, versus a dropped SSE connection EventSource reconnects
// automatically), so it gets the majority of the 20s the two constants
// summed to under the old shared design.
//
// This also has to comfortably cover releaseSendClaim's own detached 5s
// context (subscribe.go) — the one piece of this sequence Close's own Wait
// does NOT bound (see releaseSendClaim's doc comment): a job that fails
// (including one cancelled by Close's own sendCtx cancellation) releases
// its claim on a context timed from when THAT release began, not from when
// Close was called, so in the worst case Close's Wait needs to cover very
// nearly the full 5s of a release that started right at the end of its own
// budget. 15s leaves 3x headroom over that 5s figure — a splitting-the-
// budget fix alone is judged sufficient (no separate tracking of the
// detached release context is added) PROVIDED this constant is kept
// meaningfully above 5s; do not shrink it without re-deriving that margin.
//
// deploy/systemd/opencircuit.service's TimeoutStopSec must exceed
// shutdownServerTimeout + subscribeCloseTimeout (currently 20s combined),
// or systemd SIGKILLs the process before this sequence gets the chance to
// finish on its own.
//
// var, not const: see shutdownServerTimeout's doc comment above.
var subscribeCloseTimeout = 15 * time.Second

// workerCloseTimeout bounds sendWorker.Stop ALONE, on its own independent
// budget per #0087's rule — sized to cover one in-flight message's SES call
// (sendMessageTimeout, internal/mailing/worker.go) plus its status write
// (writeStatusTimeout), not against any measured machine load (AGENTS.md
// §5). If this budget is exceeded, Stop returns context.DeadlineExceeded
// and the process exits anyway; the consequence is exactly the §6 crash
// window worker.go's package doc comment already documents as the designed
// worst case, not a new failure mode this timeout introduces.
//
// var, not const: see shutdownServerTimeout's doc comment above — the
// wiring test shrinks this to exercise the budget deterministically.
var workerCloseTimeout = 10 * time.Second

// outboxWorkerCloseTimeout bounds outboxWorker.Stop ALONE (#0126), the same
// independent-budget shape workerCloseTimeout establishes above. Sized
// identically: one in-flight message's send (sendMessageTimeout) plus its
// status write (writeStatusTimeout), the same two constants
// outboxOrphanStaleAfter (internal/mailing/outbox_worker.go) is itself
// derived from.
var outboxWorkerCloseTimeout = 10 * time.Second

// outreachPublisherCloseTimeout bounds outreachPublisher.Stop ALONE (#0545),
// the same independent-budget shape as the two worker timeouts above. That
// call also stops the publisher's tracker (#0547), within this same budget.
var outreachPublisherCloseTimeout = 10 * time.Second

// warnPartialPostingCredentials logs one warning per posting channel that has
// some but not all of its credentials, naming the missing variable and never
// a value. The clients trim their credentials, so values are compared trimmed
// here too, and a variable set to whitespace only is reported as such rather
// than silently read as unset (#0553).
func warnPartialPostingCredentials(cfg *config.Config, log *slog.Logger) {
	vars := []struct{ name, val string }{
		{"BLUESKY_HANDLE", cfg.BlueskyHandle},
		{"BLUESKY_APP_PASSWORD", cfg.BlueskyAppPassword},
		{"MASTODON_BASE_URL", cfg.MastodonBaseURL},
		{"MASTODON_TOKEN", cfg.MastodonToken},
	}
	for _, v := range vars {
		if v.val != "" && strings.TrimSpace(v.val) == "" {
			log.Warn("outreach: " + v.name + " is set but contains only whitespace; it is treated as unset")
		}
	}
	has := func(v string) bool { return strings.TrimSpace(v) != "" }
	if has(cfg.BlueskyHandle) && !has(cfg.BlueskyAppPassword) {
		log.Warn("outreach: Bluesky is not configured: BLUESKY_APP_PASSWORD is missing")
	}
	if !has(cfg.BlueskyHandle) && has(cfg.BlueskyAppPassword) {
		log.Warn("outreach: Bluesky is not configured: BLUESKY_HANDLE is missing")
	}
	if has(cfg.MastodonBaseURL) && !has(cfg.MastodonToken) {
		log.Warn("outreach: Mastodon is not configured: MASTODON_TOKEN is missing")
	}
	if !has(cfg.MastodonBaseURL) && has(cfg.MastodonToken) {
		log.Warn("outreach: Mastodon is not configured: MASTODON_BASE_URL is missing")
	}
}

// activeConnSet records the connections http.Server reports as not yet
// idle, keyed by remote address, so a shutdown that outlives its grace
// budget can name what it was still waiting on (#0536) instead of
// surfacing a bare expired deadline that is indistinguishable between a
// benign long-lived SSE stream and a genuine hang. It exists only for
// that report: it is wired in as the server's ConnState callback, which
// is purely observational, and it deliberately mirrors the states
// http.Server's own quiescence check treats as busy — new, active and
// hijacked connections are exactly the ones that keep shutdown waiting;
// idle and closed ones cannot.
//
// The snapshot is read after the shutdown budget has already expired, so
// a connection may have gone idle in the gap; the report is the state at
// the moment of reading, not an atomic view of the expiry instant.
type activeConnSet struct {
	mu    sync.Mutex
	conns map[string]string
}

func newActiveConnSet() *activeConnSet {
	return &activeConnSet{conns: make(map[string]string)}
}

// track is the ConnState callback. http.ConnState transitions are
// sequential per connection, so a state change to a busy value re-adds
// the address and any other value retires it; the same remote address can
// therefore only ever appear once, and only while it is busy.
func (t *activeConnSet) track(c net.Conn, s http.ConnState) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch s {
	case http.StateNew, http.StateActive, http.StateHijacked:
		if t.conns == nil {
			t.conns = make(map[string]string)
		}
		t.conns[c.RemoteAddr().String()] = s.String()
	default:
		delete(t.conns, c.RemoteAddr().String())
	}
}

// allNew reports whether at least one connection is recorded and every
// recorded connection is still in http.StateNew (#0598). An empty set is
// false: that case keeps its existing "went idle between the deadline and
// this report" report rather than being treated as a clean drain.
func (t *activeConnSet) allNew() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.conns) == 0 {
		return false
	}
	for _, st := range t.conns {
		if st != http.StateNew.String() {
			return false
		}
	}
	return true
}

// describe returns a compact, deterministic summary of the connections
// still recorded as busy, e.g. "1 connection(s): 127.0.0.1:52311 active",
// or a note that the set is empty — which after a timed-out shutdown
// means the connections went idle between the deadline and this read.
func (t *activeConnSet) describe() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.conns) == 0 {
		return "none (connections went idle between the deadline and this report)"
	}
	addrs := make([]string, 0, len(t.conns))
	for addr := range t.conns {
		addrs = append(addrs, addr)
	}
	sort.Strings(addrs)
	parts := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		parts = append(parts, addr+" "+t.conns[addr])
	}
	return fmt.Sprintf("%d connection(s): %s", len(t.conns), strings.Join(parts, ", "))
}
