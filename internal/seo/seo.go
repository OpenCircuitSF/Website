// Package seo server-injects per-route <title>, description, and Open
// Graph / Twitter Card tags into the built SPA's index.html before it is
// served, plus generates sitemap.xml and robots.txt (#0019, #0020).
//
// Social crawlers (Discord, Slack, iMessage, X, Facebook, LinkedIn) fetch a
// URL's raw HTML and never execute JavaScript, so a plain single-page app
// gives every shared link the same generic preview card. PRD §3.4 calls this
// "the single most important technical detail for a site whose whole job is
// receiving social traffic."
//
// Design (PRD §7.4):
//  1. Hold the built index.html in memory with placeholder markers (see
//     web/index.html's %%OC_*%% tokens) for title, description, og:title,
//     og:description, og:image, og:url, og:type, twitter:card,
//     twitter:title, twitter:description (#0273 -- both mirror og:title/
//     og:description at substitution time rather than being independent
//     RouteMeta fields), and (#0055) a schema.org Event JSON-LD block for a
//     workshop detail page. og:site_name is a static literal in
//     web/index.html, not a token -- it never varies by route (#0273).
//  2. On each request, match the path against a route table: a compiled-in
//     table for the static marketing routes, the workshop store for
//     /events/{slug} (nil only under STORAGE=json, which has no
//     workshops-table backing -- falls back to the generic default), the
//     archive source for /archive/{slug} (#0123; nil only under
//     STORAGE=json, which has no email_campaigns-table backing either --
//     same fallback), and a distinct default for unknown paths (404).
//  3. Substitute and serve. Every substituted meta-tag value is
//     HTML-escaped; the JSON-LD token is not (see jsonld.go's doc comment
//     on eventJSONLD for why that's still safe).
//  4. Cache the rendered bytes per resolved metadata bucket (not per raw
//     path -- #0073) with a short TTL and a bounded entry count; invalidate
//     via Site.Invalidate -- originally on workshop mutation, widened by
//     #0319 to also cover the admin campaign archive toggle and the send
//     worker's own archive-publish transition.
//
// internal/handlers/routes.go remains the single source of truth for "is
// this path real" (IsKnownRoute) -- this package imports it rather than
// re-deriving its own route table, per both issues' Notes.
package seo

import (
	"html"
	"strings"
	"sync"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/handlers"

	"github.com/brennanMKE/OpenCircuitSF/internal/guides"
)

// Placeholder tokens substituted into the built index.html. Must match the
// literal %%OC_*%% markers in web/index.html exactly -- a mismatch here means
// a token is left unsubstituted in the served HTML rather than failing loudly,
// which is why seo_test.go asserts every token is gone from rendered output.
const (
	tokenTitle         = "%%OC_TITLE%%"
	tokenDescription   = "%%OC_DESCRIPTION%%"
	tokenOGTitle       = "%%OC_OG_TITLE%%"
	tokenOGDescription = "%%OC_OG_DESCRIPTION%%"
	tokenOGImage       = "%%OC_OG_IMAGE%%"
	tokenOGURL         = "%%OC_OG_URL%%"
	tokenOGType        = "%%OC_OG_TYPE%%"
	tokenTwitterCard   = "%%OC_TWITTER_CARD%%"
	tokenJSONLD        = "%%OC_JSONLD%%"

	// tokenTwitterTitle/tokenTwitterDescription (#0273) back
	// twitter:title/twitter:description explicitly, rather than relying on
	// Twitter/X's own documented fallback to og:title/og:description.
	// Deliberately NOT new RouteMeta fields: they always mirror
	// m.OGTitle/m.OGDescription at substitution time (see substitute
	// below), so there is exactly one value per route to keep correct, not
	// two that could drift. twitter:image is deliberately not added at all
	// -- Twitter/X falls back to og:image, and a second copy of the same
	// URL is one more thing to drift out of sync.
	tokenTwitterTitle       = "%%OC_TWITTER_TITLE%%"
	tokenTwitterDescription = "%%OC_TWITTER_DESCRIPTION%%"

	// tokenCanonical (#0529) is substituted with a complete
	// `<link rel="canonical" href="...">` element for every indexable
	// public route, or the empty string for every other one -- private and
	// token routes, the generic fallback, the 404 default, and unknown or
	// draft slugs must never emit a canonical, so the element is built
	// server-side (canonicalLink below) rather than living statically in
	// the template with an href that could only be blanked by hand. Like
	// tokenJSONLD and tokenBody, the value is a self-contained HTML element
	// substituted unescaped as a whole; the URL inside it IS
	// html.EscapeString'd at build time (see canonicalLink).
	tokenCanonical = "%%OC_CANONICAL%%"

	// tokenBody (#0519) is substituted inside web/index.html's <div
	// id="app">...</div> with server-rendered fallback content -- an
	// <h1>, the route's main text, and plain nav links -- for every public
	// route, and with the empty string for every private/token/unknown
	// route (see fallback.go's renderPage). This is what makes a crawler
	// that never executes JavaScript, or a link-preview fetcher, see a
	// heading and text at all: web/src/main.ts's prepareMountTarget clears
	// #app before Svelte's mount() appends the real view, so the two never
	// coexist. Do NOT spell this token literally in an explanatory HTML
	// comment -- TestSourceTemplate_EachTokenAppearsExactlyOnce counts it,
	// and strings.NewReplacer would substitute a second, commented-out
	// occurrence just as readily as the real one (the #0055 review bounce
	// this rule was written from).
	tokenBody = "%%OC_BODY%%"

	// tokenBuild is the running build's identity, stamped into a
	// <meta name="oc-build"> tag so the SPA can compare it with
	// GET /api/version (#0715). Empty until SetBuildID is called.
	tokenBuild = "%%OC_BUILD%%"
)

// defaultCacheTTL is the short TTL PRD §7.4 calls for on the rendered
// index.html cache. Short enough that a workshop edit made without going
// through Site.Invalidate (a manual DB fix, say) is still visible within a
// minute; long enough that a burst of crawler/bot traffic against one path
// doesn't re-render on every request.
const defaultCacheTTL = 60 * time.Second

// maxCacheEntries bounds Renderer.cache regardless of what keying scheme
// populates it -- defense in depth against a future re-keying reintroducing
// unbounded growth, which is exactly the defect #0073 fixed: the cache used
// to be keyed by raw request path, so 25,000 unauthenticated requests to
// distinct unknown paths grew RSS from ~59 MB to ~212 MB (~6 KB retained per
// distinct path, never pruned). Keying by resolved metadata bucket (below)
// already collapses the actual attack surface -- every unknown path shares
// one entry -- but this cap exists so that property is not the only thing
// standing between the cache and unbounded growth.
//
// The realistic keyspace is tiny: the handful of static routes, one fallback
// bucket, one not-found bucket, one entry per distinct *published or
// canceled* workshop slug actually requested (bounded by real catalog size,
// not by how many distinct paths an attacker can invent -- canceled joined
// published at #0055, once a canceled workshop's cached rendering started
// carrying its own per-workshop JSON-LD and could no longer safely share the
// single fallback bucket with every other canceled/draft/unknown slug, see
// resolve's doc comment), and one entry per distinct published archive slug
// actually requested (#0123, same bound reasoning). 512 is comfortable
// headroom above that and should almost never be reached in practice.
//
// Eviction policy: a write that would grow the cache past the bound flushes
// the entire cache first, then inserts the new entry. A full flush rather
// than a partial (e.g. LRU) eviction mirrors Invalidate's existing reasoning
// below: re-rendering is cheap (a string substitution over an in-memory
// template), so a hard cap that occasionally costs one wasted generation is
// simpler to reason about than per-entry recency bookkeeping.
const maxCacheEntries = 512

// Cache keys for the two buckets that aren't an exact static-route path.
// Prefixed with a NUL byte so they can never collide with a real URL path
// (which always starts with "/"), and distinguished from a
// "workshop:{slug}" key by construction.
const (
	cacheKeyFallback = "\x00fallback"
	cacheKeyNotFound = "\x00notfound"
)

// RouteMeta is the set of substituted values for one route.
type RouteMeta struct {
	Title         string
	Description   string
	OGTitle       string
	OGDescription string
	OGImage       string
	OGURL         string
	OGType        string
	TwitterCard   string

	// Canonical (#0529) is the route's absolute canonical URL, emitted as a
	// whole `<link rel="canonical">` element by canonicalLink. Set ONLY for
	// indexable public routes, and required to equal OGURL there (pinned by
	// TestRender_CanonicalMatchesOGURLOnIndexableRoutes) — both are built
	// from baseURL + the route's own path, so a URL variant that carries a
	// query string still canonicalizes to the parameter-free form. Empty
	// for every private/token route, the fallback and not-found buckets,
	// and any unknown/draft/withheld slug: a canonical pointing at a page
	// that is not publicly available (or at the site root from a page that
	// is not the site root) would be worse than none, so none is emitted.
	Canonical string

	// JSONLD is the complete `<script type="application/ld+json">...</script>`
	// block for #0055's schema.org Event data, or "" for every route that
	// isn't a qualifying workshop detail page (see jsonld.go). Unlike the
	// fields above, this is not run through html.EscapeString in substitute
	// -- it is already-escaped, self-contained JSON built by
	// encoding/json.Marshal.
	JSONLD string

	// page (#0519) carries what renderPage (fallback.go) needs to build the
	// server-rendered fallback content substituted into tokenBody: which
	// kind of page this route is, and (for a workshop or archive detail
	// page) the already-fetched record. Unexported -- it is populated by
	// this package's own route-meta functions below, never by a caller.
	page pageContent
}

// Renderer holds the built index.html template in memory and produces a
// per-path rendering of it with RouteMeta substituted in. It is safe for
// concurrent use.
type Renderer struct {
	template []byte
	baseURL  string // canonical origin, no trailing slash, e.g. "https://www.opencircuitsf.com"
	static   map[string]RouteMeta
	notFound RouteMeta
	fallback RouteMeta
	workshop WorkshopSource // nilable -- see WorkshopSource doc
	archive  ArchiveSource  // nilable -- see ArchiveSource doc (#0123)
	posts    PostsSource    // nilable; guarded by mu (#0747)

	ttl time.Duration
	now func() time.Time // injectable for deterministic tests

	mu    sync.RWMutex
	cache map[string]cacheEntry
	build string // guarded by mu; see SetBuildID (#0715)
}

// setPostsSource gives the /feed fallback its source and clears the render
// cache (#0747). Unexported, like the other invalidation-shaped methods
// (invalidator_satisfier_guard_test.go).
func (r *Renderer) setPostsSource(src PostsSource) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.posts = src
	r.cache = make(map[string]cacheEntry)
}

// SetBuildID sets the build identity substituted for tokenBuild and clears
// the render cache so no page keeps the old value (#0715).
func (r *Renderer) SetBuildID(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.build = id
	r.cache = make(map[string]cacheEntry)
}

type cacheEntry struct {
	body    []byte
	expires time.Time
}

// NewRenderer constructs a Renderer over the given built index.html template
// bytes (web.DistFS()'s index.html in production; an in-memory fixture in
// tests) and the canonical base URL (e.g. cfg.BaseURL, no trailing slash).
// source may be nil -- nil only under STORAGE=json, which has no
// workshops-table backing -- in which case /events/{slug} requests fall
// back to the generic default metadata (still served with SPAHandler's own
// 200, since the path matches the known dynamic pattern regardless of
// whether the slug exists). archive (#0123) may likewise be nil under that
// same STORAGE=json path, which has no email_campaigns-table backing
// either, with the identical fallback for /archive/{slug}.
func NewRenderer(template []byte, baseURL string, source WorkshopSource, archive ArchiveSource) *Renderer {
	return newRenderer(template, baseURL, source, archive, defaultGuideArt)
}

// newRenderer is NewRenderer with the guide art set injected (#0709).
func newRenderer(template []byte, baseURL string, source WorkshopSource, archive ArchiveSource, art map[string]guideArt) *Renderer {
	baseURL = strings.TrimSuffix(baseURL, "/")
	r := &Renderer{
		template: template,
		baseURL:  baseURL,
		workshop: source,
		archive:  archive,
		ttl:      defaultCacheTTL,
		now:      time.Now,
		cache:    make(map[string]cacheEntry),
	}
	r.static = defaultStaticRouteMeta(baseURL, art)
	r.fallback = defaultFallbackMeta(baseURL)
	r.notFound = defaultNotFoundMeta(baseURL)
	return r
}

// defaultStaticRouteMeta builds the compiled-in route table required by
// #0019's acceptance criteria: distinct metadata for /, /about, /events,
// and /subscribe. /privacy was added at #0070 for the same reason /about was
// added at #0019: a route worth sharing gets its own title/description
// rather than the generic fallback below. /archive was added at #0123 (PRD
// §6.8) for the same reason: the archive index is the site's only recurring
// indexable page.
func defaultStaticRouteMeta(baseURL string, art map[string]guideArt) map[string]RouteMeta {
	image := baseURL + "/og-default.png"
	m := map[string]RouteMeta{
		"/": {
			Title:         "Open Circuit SF — Hands-on electronics workshops in San Francisco",
			Description:   "A hands-on electronics workshop and community space in San Francisco. Solder, build, and learn at in-person workshops.",
			OGTitle:       "Open Circuit SF",
			OGDescription: "A hands-on electronics workshop and community space in San Francisco.",
			OGImage:       image,
			OGURL:         baseURL + "/",
			Canonical:     baseURL + "/",
			OGType:        "website",
			TwitterCard:   "summary_large_image",
			// #0530: the Organization + WebSite @graph (jsonld.go), built
			// once at construction from fixed brand constants -- nothing
			// here varies per request.
			// #0530: the Organization + WebSite @graph (jsonld.go), built
			// once at construction from fixed brand constants -- nothing
			// here varies per request.
			JSONLD: homeJSONLD(baseURL),
			// #0523: the home page's raw HTML also carries the live "Next
			// up" list, built from the same workshop source the /events
			// index reads -- see fallback.go's pageHome branch.
			page: pageContent{kind: pageHome},
		},
		"/about": {
			Title:         "About — Open Circuit SF",
			Description:   "What Open Circuit SF is, who runs it, and why it exists: a hands-on electronics workshop and community space in San Francisco.",
			OGTitle:       "About Open Circuit SF",
			OGDescription: "What Open Circuit SF is, who runs it, and why it exists.",
			OGImage:       image,
			OGURL:         baseURL + "/about",
			Canonical:     baseURL + "/about",
			OGType:        "website",
			TwitterCard:   "summary_large_image",
			page:          pageContent{kind: pageStatic, path: "/about"},
		},
		"/privacy": {
			Title:         "Privacy Policy — Open Circuit SF",
			Description:   "What Open Circuit SF collects when you subscribe (email, interests, signup IP, UTM source), why, how long it's kept, and how to unsubscribe or request erasure.",
			OGTitle:       "Privacy Policy — Open Circuit SF",
			OGDescription: "What Open Circuit SF collects, why, and how to leave.",
			OGImage:       image,
			OGURL:         baseURL + "/privacy",
			Canonical:     baseURL + "/privacy",
			OGType:        "website",
			TwitterCard:   "summary_large_image",
			page:          pageContent{kind: pageStatic, path: "/privacy"},
		},
		"/events": {
			Title:         "Events — Open Circuit SF",
			Description:   "Upcoming workshops, hack nights and other hands-on electronics events from Open Circuit SF in San Francisco.",
			OGTitle:       "Events at Open Circuit SF",
			OGDescription: "Upcoming hands-on electronics events in San Francisco.",
			OGImage:       image,
			OGURL:         baseURL + "/events",
			Canonical:     baseURL + "/events",
			OGType:        "website",
			TwitterCard:   "summary_large_image",
			page:          pageContent{kind: pageWorkshopsIndex},
		},
		"/subscribe": {
			Title:         "Subscribe — Open Circuit SF",
			Description:   "Get notified about new events at Open Circuit SF, San Francisco's hands-on electronics workshop space.",
			OGTitle:       "Subscribe to Open Circuit SF",
			OGDescription: "Get notified about new events.",
			OGImage:       image,
			OGURL:         baseURL + "/subscribe",
			Canonical:     baseURL + "/subscribe",
			OGType:        "website",
			TwitterCard:   "summary_large_image",
			page:          pageContent{kind: pageStatic, path: "/subscribe"},
		},
		// #0123, PRD §6.8: the archive index -- past campaign emails as a
		// permanent, indexable page. "the only recurring indexable content
		// the site will have," per that section's own reasoning.
		"/archive": {
			Title:         "Archive — Open Circuit SF",
			Description:   "Past emails from Open Circuit SF: event announcements and updates from San Francisco's hands-on electronics workshop space.",
			OGTitle:       "Archive — Open Circuit SF",
			OGDescription: "Past emails from Open Circuit SF.",
			OGImage:       image,
			OGURL:         baseURL + "/archive",
			Canonical:     baseURL + "/archive",
			OGType:        "website",
			TwitterCard:   "summary_large_image",
			page:          pageContent{kind: pageArchiveIndex},
		},
		// #0656: the guide index. Each guide's own entry is added below.
		"/guides": {
			Title:         "Guides — Open Circuit SF",
			Description:   "Short, hands-on electronics explainers from Open Circuit SF: one idea each, with something to press, drag or break.",
			OGTitle:       "Guides — Open Circuit SF",
			OGDescription: "Short, hands-on electronics explainers: one idea each, with something to press, drag or break.",
			OGImage:       image,
			OGURL:         baseURL + "/guides",
			Canonical:     baseURL + "/guides",
			OGType:        "website",
			TwitterCard:   "summary_large_image",
			page:          pageContent{kind: pageGuidesIndex},
		},
		// #0747: the posts feed page. Default card; items have anchors, not pages.
		"/feed": {
			Title:         "The Feed — Open Circuit SF",
			Description:   "What Open Circuit SF has posted lately on Bluesky and Mastodon: event announcements, guides and notes, in one place.",
			OGTitle:       "The Feed — Open Circuit SF",
			OGDescription: "What Open Circuit SF has posted lately.",
			OGImage:       image,
			OGURL:         baseURL + "/feed",
			Canonical:     baseURL + "/feed",
			OGType:        "website",
			TwitterCard:   "summary_large_image",
			page:          pageContent{kind: pageFeedIndex},
		},
	}
	// #0656: every guide in the embedded catalog gets its own title,
	// description (its plain-text meta description, normally the hook),
	// canonical and per-guide OG card at /guides/{slug}/og.png -- social
	// crawlers do not run JS, so this is the only preview they see.
	for _, g := range guides.All() {
		m[g.Path()] = RouteMeta{
			Title:         g.Title + " — Open Circuit SF",
			Description:   g.Description,
			OGTitle:       g.Title,
			OGDescription: g.Description,
			OGImage:       guideOGImage(baseURL, g.Slug, art),
			OGURL:         baseURL + g.Path(),
			Canonical:     baseURL + g.Path(),
			OGType:        "article",
			TwitterCard:   "summary_large_image",
			page:          pageContent{kind: pageGuide, guide: g.Slug},
		}
	}
	// #0735: every docs page, its title and description read from its own
	// content JSON, so adding a docs page needs no entry here.
	for _, p := range docsPaths() {
		sp := staticPages[p]
		m[p] = RouteMeta{
			Title:         sp.Title,
			Description:   sp.Description,
			OGTitle:       sp.H1,
			OGDescription: sp.Description,
			OGImage:       image,
			OGURL:         baseURL + p,
			Canonical:     baseURL + p,
			OGType:        "website",
			TwitterCard:   "summary_large_image",
			page:          pageContent{kind: pageStatic, path: p},
		}
	}
	return m
}

// defaultFallbackMeta is used for a path that IS in handlers.IsKnownRoute
// (so SPAHandler serves it with 200) but has no dedicated entry above --
// the Phase 1 auth/account views (/login, /account, /admin, /confirm,
// /preferences, /unsubscribe, /subscribe/thanks, /register/verify,
// /recover/verify). These are never meant to be shared as social previews,
// so a generic card is correct, not a bug.
func defaultFallbackMeta(baseURL string) RouteMeta {
	return RouteMeta{
		Title:         "Open Circuit SF",
		Description:   "A hands-on electronics workshop and community space in San Francisco.",
		OGTitle:       "Open Circuit SF",
		OGDescription: "A hands-on electronics workshop and community space in San Francisco.",
		OGImage:       baseURL + "/og-default.png",
		OGURL:         baseURL + "/",
		OGType:        "website",
		TwitterCard:   "summary_large_image",
	}
}

// defaultNotFoundMeta is the distinct 404 default carried in from #0022's
// review: a real title and description of its own (not a copy of the site
// default), and no expectation of a meaningful OG card beyond the default
// image from #0021 -- a 404 should not be shared as a preview.
func defaultNotFoundMeta(baseURL string) RouteMeta {
	return RouteMeta{
		Title:         "Page Not Found — Open Circuit SF",
		Description:   "The page you're looking for doesn't exist or may have moved.",
		OGTitle:       "Page Not Found",
		OGDescription: "The page you're looking for doesn't exist or may have moved.",
		OGImage:       baseURL + "/og-default.png",
		OGURL:         baseURL + "/",
		OGType:        "website",
		TwitterCard:   "summary",
	}
}

// resolve determines both the RouteMeta for a request path AND the cache
// bucket key its rendered bytes belong under, in priority order: (1) an
// exact static-route entry, keyed by the path itself -- bounded to len(r.static)
// entries, (2) a workshop-detail match resolved against the workshop source,
// keyed by "workshop:" + slug -- bounded by the number of distinct
// published-or-canceled workshops actually requested, not by how many
// distinct paths a client can invent, (3) an archive-detail match resolved
// against the archive source (#0123), keyed by "archive:" + slug -- same
// bound, over distinct published archive entries actually requested, (4) the
// known-but-uncataloged fallback, which is byte-identical for every route
// that reaches it and therefore shares ONE cache key regardless of which
// such route was requested, or (5) the not-found default when
// handlers.IsKnownRoute rejects the path -- also byte-identical across every
// unknown path, so it too shares one cache key. This is the fix for #0073:
// caching by raw request path let an unauthenticated client grow the cache
// without bound by requesting distinct nonexistent paths, even though every
// one of them renders the identical not-found body.
//
// normalizedPath is the path AFTER trailing-slash normalization, matching
// handlers.IsKnownRoute's own normalization so the two never disagree about
// which bucket a path falls into.
func (r *Renderer) resolve(normalizedPath string) (cacheKey string, meta RouteMeta) {
	if m, ok := r.static[normalizedPath]; ok {
		return normalizedPath, m
	}
	if slug, ok := handlers.WorkshopDetailSlug(normalizedPath); ok {
		if m, ok := r.workshopRouteMeta(slug); ok {
			return "workshop:" + slug, m
		}
		// Matches the dynamic pattern but nothing worth its own cache entry
		// was found (unknown slug, draft, or a workshop source error) --
		// still a "known" path per handlers.IsKnownRoute (SPAHandler serves
		// 200), so it gets the generic fallback rather than the 404 default.
		return cacheKeyFallback, r.fallback
	}
	if slug, ok := handlers.ArchiveDetailSlug(normalizedPath); ok {
		if m, ok := r.archiveRouteMeta(slug); ok {
			return "archive:" + slug, m
		}
		// Matches the dynamic pattern but nothing worth its own cache
		// entry was found (unknown slug, not yet sent, withheld, or an
		// ArchiveSource error) -- still a "known" path (SPAHandler serves
		// 200; the JSON API's own GET /api/archive/{slug} is what
		// actually answers 404/410), so it gets the generic fallback
		// rather than the 404 default, mirroring the workshop case above.
		return cacheKeyFallback, r.fallback
	}
	if handlers.IsKnownRoute(normalizedPath) {
		return cacheKeyFallback, r.fallback
	}
	return cacheKeyNotFound, r.notFound
}

// workshopRouteMeta looks up slug in the configured WorkshopSource and
// builds the RouteMeta for a /events/{slug} request, including #0055's
// JSON-LD (jsonld.go's eventJSONLD).
//
// ok=false (share the generic fallback bucket, resolve's caller) for: no
// WorkshopSource configured, an unknown slug, a workshop source error, a
// draft workshop, or (#0171) a canceled workshop that was never actually
// published (w.Published false -- draft -> canceled leaves published_at
// NULL) -- none of these are ever public, so there is nothing
// workshop-specific to cache under its own key.
//
// ok=true for BOTH WorkshopPublished and WorkshopCanceled workshops that
// HAVE been published (w.Published true), which is a deliberate divergence
// from this function's pre-#0055 behavior (published only): a canceled
// workshop's <title>/og:* fields still come from r.fallback, unchanged, per
// #0135's review ruling that internal/seo's social-card/sitemap behavior for
// canceled workshops stays as it was -- but eventJSONLD builds real,
// per-workshop EventCancelled JSON-LD for it, and that per-workshop data
// must not be cached under the single shared cacheKeyFallback bucket
// alongside every OTHER canceled/draft/unknown slug, or two different
// canceled workshops' pages would leak each other's structured data. Giving
// canceled its own "workshop:{slug}" cache key (via resolve) is what
// prevents that, at the cost of widening the cache's keyspace bound from
// "published workshops" to "published-or-canceled workshops" -- see
// maxCacheEntries' doc comment. The w.Published guard (#0171) keeps a
// never-published canceled draft out of that widened keyspace entirely, the
// same way it is kept off the sitemap and the JSON API's detail route.
func (r *Renderer) workshopRouteMeta(slug string) (RouteMeta, bool) {
	if r.workshop == nil {
		return RouteMeta{}, false
	}
	w, ok, err := r.workshop.WorkshopBySlug(slug)
	if err != nil || !ok || (w.Status != WorkshopPublished && w.Status != WorkshopCanceled) || !w.Published {
		return RouteMeta{}, false
	}

	jsonld := eventJSONLD(w, r.baseURL)

	if w.Status != WorkshopPublished {
		// Canceled (or any other non-published, non-draft status): generic
		// <title>/og:* fallback content, but its own cache entry so its
		// JSON-LD isn't shared with any other slug.
		m := r.fallback
		m.JSONLD = jsonld
		// #0519: page is set on the COPIED m (not r.fallback itself), so the
		// canceled workshop's own body still renders into tokenBody even
		// though its <title>/og:* stay generic -- see renderPage's
		// pageWorkshop case for the canceled-notice text this produces.
		m.page = pageContent{kind: pageWorkshop, workshop: w}
		return m, true
	}

	// #0273: cover_image stays the override, unchanged. When unset, the
	// fallback is now the per-workshop generated card (WorkshopCardHandler,
	// site.go) rather than the one shared og-default.png -- but ONLY when
	// workshopIsCardable(w) agrees, the exact same pure predicate
	// Renderer.cardableWorkshop applies after its own store lookup, so the
	// two call sites structurally cannot drift apart (#0273's plan §7)
	// without a second WorkshopBySlug lookup here: w was already fetched
	// once, above, and cmd/opencircuit/seo_wiring_test.go's
	// TestMountAndServe_WorkshopMutationInvalidatesSharedSEOSite pins the
	// exact number of WorkshopBySlug calls a real render performs, so a
	// second lookup in this branch is not merely wasteful, it is a pinned
	// regression.
	image := absoluteURL(r.baseURL, w.CoverImage)
	if image == "" {
		if workshopIsCardable(w) {
			image = r.baseURL + "/events/" + slug + "/og.png"
		} else {
			image = r.baseURL + "/og-default.png"
		}
	}
	title := w.Title + " — Open Circuit SF"
	return RouteMeta{
		Title:         title,
		Description:   w.Summary,
		OGTitle:       w.Title,
		OGDescription: w.Summary,
		OGImage:       image,
		OGURL:         r.baseURL + "/events/" + slug,
		Canonical:     r.baseURL + "/events/" + slug,
		OGType:        "website",
		TwitterCard:   "summary_large_image",
		JSONLD:        jsonld,
		page:          pageContent{kind: pageWorkshop, workshop: w},
	}, true
}

// workshopIsCardable is the one predicate both workshopRouteMeta's
// per-workshop og:image branch and Renderer.cardableWorkshop (in turn used
// by Site.WorkshopCardHandler, site.go) must agree on, given an
// already-resolved Workshop: Status == WorkshopPublished && Published.
// Extracted into a pure function over data already in hand -- rather than
// left as inline conditions duplicated in both places, or as a second
// WorkshopBySlug lookup repeating cardableWorkshop's own -- is #0273's
// answer to AGENTS.md §8's general lesson that a boolean condition
// duplicated in two places eventually drifts, without adding a second store
// read that a real request doesn't need: workshopRouteMeta already has w in
// hand from its own lookup, and
// cmd/opencircuit/seo_wiring_test.go's
// TestMountAndServe_WorkshopMutationInvalidatesSharedSEOSite pins the exact
// number of WorkshopBySlug calls one render performs, so re-querying the
// store here would be an observable regression, not just redundant work.
//
// Deliberately narrower than workshopRouteMeta's own top-of-function gate
// (which also accepts WorkshopCanceled, so a canceled workshop can still
// carry its own #0055 JSON-LD): a canceled workshop must keep the generic
// og-default.png fallback per #0135's ruling, so it must never be
// considered cardable.
func workshopIsCardable(w Workshop) bool {
	return w.Status == WorkshopPublished && w.Published
}

// cardableWorkshop looks up slug and reports whether it is a real,
// cardable workshop per workshopIsCardable. The sole caller is
// Site.WorkshopCardHandler (site.go) -- workshopRouteMeta does its own
// WorkshopBySlug lookup and applies workshopIsCardable directly to the
// result it already has, rather than calling this method, to avoid a
// second lookup per render (see workshopIsCardable's doc comment).
//
// ok=false for: no WorkshopSource configured, an unknown slug, a workshop
// source error, a draft/unpublished workshop, or (#0171) a canceled workshop
// that was never actually published (w.Published false).
func (r *Renderer) cardableWorkshop(slug string) (Workshop, bool) {
	if r.workshop == nil {
		return Workshop{}, false
	}
	w, ok, err := r.workshop.WorkshopBySlug(slug)
	if err != nil || !ok || !workshopIsCardable(w) {
		return Workshop{}, false
	}
	return w, true
}

// cardableArchive is cardableWorkshop's archive twin (#0532): it looks up
// slug and reports whether it is a published archive entry -- the same
// e.Published predicate archiveRouteMeta applies to the entry it already
// has (status 'sent' AND archive_status 'published', per the adapter's
// toSEOArchiveEntry). Draft (never sent), withheld, and unknown slugs are
// not cardable, so Site.ArchiveCardHandler 404s them rather than serving a
// generic PNG under a campaign-specific URL, which would leak the slug's
// existence (#0532 criterion 3, the same rule #0273 applies to workshops).
//
// ok=false for: no ArchiveSource configured, an unknown slug, an archive
// source error, or a campaign that is not Published.
func (r *Renderer) cardableArchive(slug string) (ArchiveEntry, bool) {
	if r.archive == nil {
		return ArchiveEntry{}, false
	}
	e, ok, err := r.archive.ArchiveEntryBySlug(slug)
	if err != nil || !ok || !e.Published {
		return ArchiveEntry{}, false
	}
	return e, true
}

// archiveRouteMeta looks up slug in the configured ArchiveSource and builds
// the RouteMeta for an /archive/{slug} request (#0123, PRD §6.8: "<title>
// from the campaign subject, meta description from the preheader,
// canonical URL, OG card"). The description itself is archiveDescription
// (description.go, #0528): preheader when set, else the body's first
// paragraph of rendered prose, else the generic sentence -- the same text
// the Atom feed's entry summaries use (#0531).
//
// The og:image (#0532) is the generated per-archive card,
// /archive/{slug}/og.png, for every campaign this function can return ok
// for: the cardableArchive gate below IS this function's own Published
// check, so the meta can never point a share card at a URL that would
// 404, mirroring workshopRouteMeta's og:image branch and its own
// cardability agreement. twitter:image needs no separate value:
// web/index.html deliberately carries no twitter:image tag and Twitter/X
// falls back to og:image (#0273's settled design, not re-litigated).
//
// ok=false (share the generic fallback bucket, resolve's caller) for: no
// ArchiveSource configured, an unknown slug, an archive source error, or a
// campaign that is not yet Published (not sent, or withheld) — mirroring
// workshopRouteMeta's own "nothing worth its own cache entry" posture for
// the equivalent states.
func (r *Renderer) archiveRouteMeta(slug string) (RouteMeta, bool) {
	if r.archive == nil {
		return RouteMeta{}, false
	}
	e, ok, err := r.archive.ArchiveEntryBySlug(slug)
	if err != nil || !ok || !e.Published {
		return RouteMeta{}, false
	}

	description := archiveDescription(e)
	title := e.Subject + " — Open Circuit SF"
	return RouteMeta{
		Title:         title,
		Description:   description,
		OGTitle:       e.Subject,
		OGDescription: description,
		OGImage:       r.baseURL + "/archive/" + slug + "/og.png",
		OGURL:         r.baseURL + "/archive/" + slug,
		Canonical:     r.baseURL + "/archive/" + slug,
		OGType:        "article",
		TwitterCard:   "summary_large_image",
		// #0530: the schema.org Article for this entry (jsonld.go) --
		// #0528's description and #0532's card, so the structured data,
		// the social card, and the page itself always agree.
		JSONLD: articleJSONLD(e, r.baseURL),
		page:   pageContent{kind: pageArchiveEntry, archive: e},
	}, true
}

// canonicalLink renders meta.Canonical as a whole `<link rel="canonical">`
// element (#0529), or the empty string when the route has none -- so private
// and token routes, the fallback and not-found buckets, and unknown, draft,
// or withheld slugs emit no canonical at all. The URL is HTML-escaped here,
// at the point of injection, exactly like every %%OC_OG_*%% value in
// substitute: baseURL comes from configuration and the path part is built
// from route tables in this package, so no user-controlled value reaches it
// today, but the element is constructed outside html.EscapeString's reach in
// substitute and must therefore carry its own.
func canonicalLink(canonical string) string {
	if canonical == "" {
		return ""
	}
	return `<link rel="canonical" href="` + html.EscapeString(canonical) + `">`
}

// absoluteURL resolves a possibly-relative asset path against baseURL. An
// already-absolute (http/https) URL is returned unchanged; an empty input
// returns "".
func absoluteURL(baseURL, urlOrPath string) string {
	if urlOrPath == "" {
		return ""
	}
	if strings.HasPrefix(urlOrPath, "http://") || strings.HasPrefix(urlOrPath, "https://") {
		return urlOrPath
	}
	if !strings.HasPrefix(urlOrPath, "/") {
		urlOrPath = "/" + urlOrPath
	}
	return baseURL + urlOrPath
}

// normalizePath applies the same trailing-slash normalization as
// handlers.IsKnownRoute (unexported there), so metaFor and the SPAHandler's
// own 200-vs-404 decision are looking at the identical string.
func normalizePath(path string) string {
	if len(path) > 1 && strings.HasSuffix(path, "/") {
		return strings.TrimSuffix(path, "/")
	}
	return path
}

// Render returns the rendered index.html bytes for path, with every
// placeholder token substituted and HTML-escaped, serving from the TTL cache
// when available. It does not decide the HTTP status code -- that remains
// SPAHandler's job (via handlers.IsKnownRoute), preserving #0022's 404
// behavior; Render only ever changes the body.
//
// The cache is keyed by resolve's bucket key, not the raw path (#0073) --
// resolving that key requires the same work as resolving the meta itself
// (including a WorkshopSource lookup for a /events/{slug} request), so
// unlike the previous per-path cache, a repeat request for a workshop-detail
// page no longer skips that lookup on a cache hit. That trades one bounded,
// indexed store read per request for eliminating the unbounded per-path
// memory growth; the substitution/escaping work itself is still cached and
// skipped on a hit.
func (r *Renderer) Render(path string) []byte {
	normalized := normalizePath(path)
	key, meta := r.resolve(normalized)

	r.mu.RLock()
	entry, ok := r.cache[key]
	r.mu.RUnlock()
	if ok && r.now().Before(entry.expires) {
		return entry.body
	}

	body, cacheable := r.substitute(meta)
	// #0519: a source error (or a RenderMarkdownPageHTML error) inside
	// renderPage still produces a usable body -- the <h1>, lede, and nav,
	// with an empty list -- but cacheable=false, so a transient store
	// failure doesn't freeze that list-less page for the whole TTL. Only a
	// cacheable render is stored.
	if cacheable {
		r.store(key, body)
	}
	return body
}

// store writes body into the cache under key, enforcing maxCacheEntries: a
// write that would grow the cache past the bound flushes it entirely first.
// See maxCacheEntries' doc comment for the eviction policy's rationale.
func (r *Renderer) store(key string, body []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.cache[key]; !exists && len(r.cache) >= maxCacheEntries {
		r.cache = make(map[string]cacheEntry)
	}
	r.cache[key] = cacheEntry{body: body, expires: r.now().Add(r.ttl)}
}

// substitute performs the actual token replacement. Every %%OC_OG_*%%-style
// value is passed through html.EscapeString -- workshop titles/summaries
// flow in from user-controlled admin input (#0051), so this is a genuine
// injection surface once <meta content="..."> receives them, not a
// defensive nicety. html.EscapeString escapes &, <, >, ' and ", which covers
// both a double-quoted attribute value and <title> text content.
//
// tokenJSONLD is deliberately NOT passed through html.EscapeString: m.JSONLD
// is either "" or a complete `<script>...</script>` element whose JSON body
// was already produced by encoding/json.Marshal (jsonld.go's eventJSONLD),
// which HTML-escapes <, >, and & itself. Running html.EscapeString over it a
// second time would corrupt the JSON (e.g. turn a literal `"` the JSON
// syntax needs into `&#34;`) rather than making it safer.
//
// tokenBody (#0519) is likewise substituted UNESCAPED, like tokenJSONLD:
// renderPage's own html/template set already produces a complete,
// self-contained HTML fragment with every interpolated value contextually
// escaped at render time (renderPage's doc comment), so a second escaping
// pass here would corrupt that markup rather than protect anything.
// strings.NewReplacer makes exactly one pass over the template and never
// rescans replacement text -- see this method's own doc comment -- so
// admin-authored text that happens to contain a token-shaped string (e.g. a
// campaign body containing the literal text "%%OC_BODY%%") cannot trigger a
// second substitution: only tokens present in r.template itself are ever
// matched.
//
// cacheable mirrors renderPage's own return: false when a source error (or
// a RenderMarkdownPageHTML error) meant the page's list/body couldn't be built,
// so Render (the sole caller) knows not to freeze that degraded body in the
// cache for the whole TTL.
func (r *Renderer) substitute(m RouteMeta) (body []byte, cacheable bool) {
	pageHTML, cacheable := r.renderPage(m.page)
	r.mu.RLock()
	build := r.build
	r.mu.RUnlock()
	replacer := strings.NewReplacer(
		tokenTitle, html.EscapeString(m.Title),
		tokenDescription, html.EscapeString(m.Description),
		tokenOGTitle, html.EscapeString(m.OGTitle),
		tokenOGDescription, html.EscapeString(m.OGDescription),
		tokenOGImage, html.EscapeString(m.OGImage),
		tokenOGURL, html.EscapeString(m.OGURL),
		tokenOGType, html.EscapeString(m.OGType),
		tokenTwitterCard, html.EscapeString(m.TwitterCard),
		tokenTwitterTitle, html.EscapeString(m.OGTitle),
		tokenTwitterDescription, html.EscapeString(m.OGDescription),
		tokenJSONLD, m.JSONLD,
		tokenCanonical, canonicalLink(m.Canonical),
		tokenBody, pageHTML,
		tokenBuild, html.EscapeString(build),
	)
	return []byte(replacer.Replace(string(r.template))), cacheable
}

// Invalidate clears every cached rendering. Named InvalidateWorkshops until
// #0325, back when create/update/publish/cancel (#0051) was its only
// trigger, called through Site.Invalidate so a stale title or cover image
// doesn't linger for up to the TTL. #0319 widened Site.Invalidate's own
// callers to the admin campaign archive toggle and the send worker's
// archive-publish transition (see Site.Invalidate's doc comment for both),
// so this method now clears cache entries for those too, through the exact
// same call. Clearing the whole cache rather than just the mutated entries
// is deliberate: it is cheap (re-render is just a string substitution over
// an in-memory template, no I/O) and simpler to reason about than tracking
// which cached paths are workshop-derived, archive-derived, or otherwise.
func (r *Renderer) Invalidate() {
	r.mu.Lock()
	r.cache = make(map[string]cacheEntry)
	r.mu.Unlock()
}
