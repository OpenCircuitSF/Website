# SEO & Social Preview Cards

`internal/seo` is fully built: per-route meta injection, `sitemap.xml`,
`robots.txt`, schema.org `Event` JSON-LD, the archive source (`#0123`), and
(`#0273`) a generated per-workshop Open Graph card. This document describes
the subsystem as it exists in this tree — every claim below was checked
against the package's source, not against the previous draft of this file.
It deliberately says nothing about what is deployed; `AGENTS.md` §7 is the
record of what production runs, and parts of what follows post-date it.

`PRD.md` §7.4 was corrected against this file's account on 2026-09-04
(`#0422`) and no longer describes the pre-implementation plan — see `## PRD
§7.4's correction` at the bottom for what changed. This file remains the
fuller reference for implementation detail; §7.4 stays a short summary by
design (`AGENTS.md` §11 is the index of those sections).

## Why this matters here specifically

The site's entire purpose is to receive social traffic — workshop
announcements shared into Discord, Slack, iMessage, X, Facebook, and
LinkedIn. None of those crawlers execute JavaScript, so a plain SPA gives
every URL the same generic card regardless of which page it actually
links to. Server-injected meta tags are the mechanism that makes sharing
work at all, not optional polish.

## Per-route meta injection

`seo.Renderer` (`internal/seo/seo.go`) holds the built `index.html`
template in memory and substitutes a fixed set of `%%OC_*%%` placeholder
tokens (`web/index.html`'s markers): `TITLE`, `DESCRIPTION`, `OG_TITLE`,
`OG_DESCRIPTION`, `OG_IMAGE`, `OG_URL`, `OG_TYPE`, `TWITTER_CARD`,
`TWITTER_TITLE`, `TWITTER_DESCRIPTION`, `CANONICAL`, and `JSONLD`. `og:site_name` is a
static literal in `web/index.html`, not a token — it never varies by
route. `twitter:title`/`twitter:description` (`#0273`) explicitly mirror
`og:title`/`og:description` at substitution time rather than being
independent fields, so there is one value per route to keep correct, not
two that can drift; `twitter:image` was deliberately not added at all —
Twitter/X falls back to `og:image` on its own.

Every substituted value is passed through `html.EscapeString` — a workshop
title or summary is admin-entered content, not a trusted constant, so this
is a real injection surface once it lands inside a `<meta content="...">`
attribute. The `JSONLD` token is the one exception: it is either `""` or a
complete `<script type="application/ld+json">...</script>` block whose
body was produced by `encoding/json.Marshal`, which already HTML-escapes
`<`, `>`, and `&` — escaping it a second time would corrupt the JSON.

The `CANONICAL` token (`#0529`) is substituted with a whole
`<link rel="canonical" href="...">` element for every indexable public
route, or an empty string for private/token routes, the 404 default, and
unknown/draft/withheld slugs — a canonical must never point at a page that
is not publicly available, so none is emitted there at all. The URL is
built from `BASE_URL`, equals `og:url` (a test pins the equality), and is
HTML-escaped like the other head values.

`Site.Middleware` (`internal/seo/site.go`) wraps `handlers.NewSPAHandler`'s
catch-all: it buffers the SPA handler's response, and if the response was
HTML, replaces the body with `Renderer.Render(path)`'s output at whatever
status the SPA handler chose (200 for a known route, 404 for a miss, and —
since `#0522` — 410 for a withheld archive campaign and 404 for an
unknown/draft/unsent slug on both `/archive/{slug}` and `/events/{slug}`,
decided by the handlers' own `SPAStatus` deep-link resolvers so the HTML
route and the JSON API can never disagree;
`#0022`'s behavior is preserved structurally, not by convention, since
`Middleware` mirrors the upstream status rather than recomputing it). A
non-HTML response — a hashed JS/CSS asset, a PNG favicon, a missing-asset
404 — passes through unchanged; `Renderer.Render` is never even called for
those.

Resolution order (`Renderer.resolve`), in priority:

1. An exact match in the compiled-in static route table — `/`, `/about`,
   `/privacy`, `/events`, `/subscribe`, `/archive` — each with its own
   title, description, and OG fields.
2. A `/events/{slug}` match, resolved against the configured
   `WorkshopSource`.
3. An `/archive/{slug}` match, resolved against the configured
   `ArchiveSource` (`#0123`).
4. The generic fallback metadata, for any other path
   `handlers.IsKnownRoute` accepts — the Phase 1 auth/account views
   (`/login`, `/account`, `/admin`, `/confirm`, `/preferences`,
   `/unsubscribe`, `/subscribe/thanks`, `/register/verify`,
   `/recover/verify`). These are never meant to be shared as social
   previews, so a generic card is correct, not a gap.
5. A distinct not-found default — its own title/description, not a copy of
   the site default — for anything `IsKnownRoute` rejects.

## Workshop and archive sources

Both `WorkshopSource` and `ArchiveSource` (`internal/seo/workshop.go`,
`internal/seo/archive.go`) are narrow interfaces the real stores are
adapted down to (`cmd/opencircuit/workshop_seo_source.go`'s
`workshopSEOSource` and `cmd/opencircuit/campaign_archive_seo_source.go`'s
`campaignArchiveSEOSource`, constructed by `main.go`'s `servePostgres`), and
both are nil-tolerant: `Renderer` and `Sitemap` accept `nil` and degrade to
the generic fallback rather than erroring, which is what lets a deploy mode
with no campaigns-table backing still work. `WorkshopSource` deliberately
returns every workshop of every status, and so does
`ArchiveSource.ArchiveEntryBySlug` for its single row: the published-only
and published-or-canceled filtering happens in `internal/seo` itself, so
`go test ./internal/seo/...` exercises it rather than trusting whatever the
real store's `WHERE` clause happens to do. `ArchiveSource.ArchiveEntries`
is the deliberate exception — it is specified to return only published
campaigns, and the real adapter gets that from
`mailing.CampaignStore.ListArchived`'s own `archive_status = 'published'`
filter — so `Sitemap.Build`'s `Published` check over that list is defence
in depth rather than the primary exclusion.

A workshop is eligible for its own metadata when
`(Status == WorkshopPublished || Status == WorkshopCanceled) &&
Published` — `Published` (`#0171`) is `true` only once the workshop has
actually gone live at least once, which keeps a canceled-before-ever-
published draft out of anything indexable. An archive entry is eligible
when `Published` (`archive_status == 'published'`, `#0123`/PRD §6.8).

## Event JSON-LD (`#0055`)

`internal/seo/jsonld.go` builds a schema.org `Event` block for a
`/events/{slug}` page — structured data for Google Rich Results,
independent of the Open Graph card. A block is only emitted when the
workshop is published-or-canceled-and-published (the same gate above)
**and** has both a start date and a location (name or address). Missing
either renders no `<script>` tag at all — Google's Event guidance treats
`name`/`startDate`/`location` as required for a non-virtual event, and a
block missing one of them fails Rich Results validation, which is worse
than omitting structured data for a workshop whose details aren't
finalized.

`eventAttendanceMode` is always `OfflineEventAttendanceMode`; there is no
online/virtual concept in `internal/workshops.Workshop` to branch on. The
organizer is always a fixed `Open Circuit SF` (with the site URL), never
derived from the workshop's own venue fields.

**Canceled workshops diverge from the social-card fallback on purpose.**
`workshopRouteMeta` still serves a canceled workshop's `<title>`/`og:*`
tags from the generic site fallback (see `## Deliberate limits` below),
but its JSON-LD is real and per-workshop, using schema.org's
`EventCancelled` status — the field schema.org designed specifically so a
search result can say "this was scheduled and got canceled" rather than
pretending the event never existed or silently vanishing it. Because that
per-workshop JSON-LD must not leak between different canceled workshops,
a canceled-and-published workshop gets its own cache entry
(`"workshop:{slug}"`), not the single shared fallback bucket every other
canceled/draft/unknown slug shares.

**Validate against Google's Rich Results Test after any change here
(`#0149`).** The tool only accepts a publicly reachable URL, so this is a
post-deploy step that `scripts/check.sh` cannot perform. Paste a workshop
detail URL into https://search.google.com/test/rich-results and record
errors *and* warnings, not just errors. The first run, on 2026-09-12
against `/events/programming-leds`, reported only two missing optional
properties, `offers` and `performer`; both are deliberately not emitted.
Repeat the run after any change to `jsonld.go`, and include a canceled
workshop next time — `EventCancelled` has not yet been through the tool.

## Sitemap and `robots.txt`

`GET /sitemap.xml` (`internal/seo/sitemap.go`) lists the curated marketing
routes (`/`, `/about`, `/privacy`, `/events`, `/subscribe`, `/archive`
— deliberately not `handlers.StaticRoutes()`, which also holds the Phase 1
auth/account/token routes that must never be indexed), every workshop with
`Status == WorkshopPublished` (draft, unpublished, **and canceled** are all
excluded — canceled workshops are absent from the sitemap on purpose, see
below), and every archive entry with `Published == true` (excludes pending
and withheld, per PRD §6.8). `<lastmod>` is data-derived (`#0533`):
`/events` from the newest published workshop's `UpdatedAt`, `/archive`
from the newest published entry's, `/` from whichever source changed most
recently — and the static copy pages (`/about`, `/privacy`, `/subscribe`)
omit it entirely, since no truthful date exists for copy that never
changes. No date comes from the clock, so a restart never changes the
sitemap when no data changed. It is cached with a 60-second TTL and rebuilt
on invalidation.

`GET /robots.txt` (`internal/seo/robots.go`) disallows `/admin`,
`/account`, `/api`, `/auth`, `/confirm`, `/preferences`, and
`/unsubscribe` — the last three are known SPA routes that carry a token in
the query string, so an indexed URL there is a token leak — and points
crawlers at `/sitemap.xml`. It has no dynamic content, so it's built once
at `Site` construction rather than cached with a TTL.

**Three `/api` prefixes are allowed back out of that blanket disallow
(`#0518`):** `/api/workshops`, `/api/archive`, and `/api/interests`. Every
public page's server-rendered `<body>` is just `<div id="app"></div>` — all
visible text (workshop listings, workshop detail, archive listings, archive
detail) is fetched by the SPA from these three endpoints
(`web/src/lib/api.ts`) — and Googlebot does not fetch a robots-disallowed
resource even while it renders JavaScript, so disallowing all of `/api`
left rendered archive and workshop pages with a header and footer but no
body text. These three are public, read-only, and carry no token, which is
exactly the reason `/confirm`, `/preferences`, and `/unsubscribe` stay
disallowed above and these do not. Google and Bing both resolve a
conflicting `Allow`/`Disallow` pair by longest match rather than line
order, so the `Allow` lines override `Disallow: /api` for just these
prefixes without needing to reorder anything. Every other `/api/*` route
(`/api/me`, `/api/events`, `/api/subscribe`, `/api/preferences`,
`/api/unsubscribe`, `/api/ses/*`) is session/admin-gated, token-bearing,
state-changing, or a server-to-server webhook. `/api/list-stats` and
`/api/crt-session` are none of those — they are public and read-only — but
they stay disallowed because they only feed Home's `aria-hidden` canvas
(counts and screen text no crawler needs), not any page's server-rendered
fallback; see `internal/seo/robots.go`'s `allowedAPIPaths` doc comment for
the full route-by-route audit.

`#0757` made it four: `Allow: /api/public/v1/` (`publicapi.Prefix`), so the
public REST API that `/llms.txt` points agents at is not disallowed. The
public registry only accepts scope-free GET operations under that prefix,
the admin API lives under a different prefix it cannot match, and the JSON
still carries `X-Robots-Tag: noindex`.

The file deliberately carries no leading `Allow: /` (`#0526`): allowing
everything is already a crawler's default, so the line was redundant under
longest-match, and under first-match semantics it let every path —
including `/admin`, `/confirm`, and `/api/me` — match an `Allow` before any
`Disallow` was ever reached, silently allowing the whole site. Omitting it
is safe under both resolution rules.

API responses also carry `X-Robots-Tag: noindex` (`seo.NoIndexAPIMiddleware`,
wired around the whole mux in `cmd/opencircuit`'s `mountAndServe`), so a
crawler may fetch the allowed JSON to render a page's text without indexing
the JSON response itself as a search result. The header is scoped to the
literal `/api/` path prefix only — the SPA shell, `/sitemap.xml`,
`/robots.txt`, and the rendered archive/workshop HTML pages it exists to
keep crawlable never carry it.

`GET /favicon.svg` is **not** part of `internal/seo`. It is a plain static
file under `web/public/` (and therefore `web/dist/`), served by
`handlers.SPAHandler`'s ordinary embedded-file lookup like any hashed
asset. An earlier draft of this document listed it as something
`internal/seo` generates; it doesn't.

## llms.txt (`#0757`)

`GET /llms.txt` is a Markdown file in the [llmstxt.org](https://llmstxt.org)
shape, built by `seo.BuildLLMsTxt` once at mount from live sources: the H1 is
`SiteName`, the blockquote is the About copy's first intro paragraph
(`seo.About()`), the Pages section is `fallbackNav` (with optional notes from
`llmsPageNotes`), the public MCP tools and REST paths are the public
registry's `Ops()`, and the Optional section uses the same `email`,
`discord` and `luma` About links `get_about` returns. A new public tool shows
up with no edit to the file. It is served as `text/plain; charset=utf-8`:
llmstxt.org names no media type, and browsers tend to download
`text/markdown` instead of showing it. It is mounted only where the public
MCP server is, so `STORAGE=json` 404s it. It lists public surfaces only; the
admin MCP server and admin API never appear (a test asserts it).

## Cache invalidation

`Site.Invalidate` (`internal/seo/site.go`) clears three caches in one
call: the per-route meta cache (`Renderer.Invalidate`), the sitemap cache
(`Sitemap.invalidate`), and the per-workshop card cache
(`cardCache.invalidate`, `#0273`). `cmd/opencircuit/main.go` constructs
exactly one `*Site` and threads the same pointer into every caller that
needs to invalidate it, so all three caches are cleared together
regardless of which caller triggered it. As of `#0319` those callers are:

- workshop create, update, and delete (`AdminWorkshopsHandler`'s `Create`,
  `Patch`, and `Delete` — publish and cancel are status changes made
  through `Patch`; `#0051`'s original trigger),
- the admin campaign archive toggle
  (`handlers.AdminCampaignArchiveHandler`), and
- the send worker's own archive-publish transition
  (`internal/mailing.Worker`, via the `ArchiveCacheInvalidator` seam).

Both the meta-render cache and the card cache are bounded (512 and 64
entries respectively) with a full-flush-on-overflow eviction policy rather
than per-entry LRU bookkeeping — re-rendering is cheap (a string
substitution, or an 8–13ms PNG render), so a hard cap that occasionally
costs one wasted regeneration is simpler to reason about. The meta cache
is additionally keyed by *resolved bucket*, not by raw request path
(`#0073`): every unknown path shares one "not found" cache entry rather
than growing the cache once per distinct path an anonymous client can
invent. The render TTL is 60 seconds, so a mutation that reaches the
database without going through `Site.Invalidate` (a manual fix, say) is
still visible within a minute.

## Server-rendered fallback content (`#0519`)

Bing's first crawl of the home page reported "H1 tag missing" — accurately:
the server's HTML for every route was `<div id="app"></div>`, empty until
the SPA bundle ran. `#0019`'s meta injection above solved this for `<title>`
and Open Graph tags, but never touched the visible body, so any client that
does not execute JavaScript (a crawler with limited rendering, a
link-preview fetcher, Bing's on-page check) saw a page with no heading, no
text, and no links.

**Decision: server fallback content inside `#app`, not Svelte SSR or
prerendering.** SSR/prerendering was ruled out for four reasons specific to
this codebase: there is no JavaScript runtime at request time (the box has
neither Node nor, per `#0509`, a Go toolchain — see `AGENTS.md` §7), the
views are not hydration-shaped (`Home.svelte` draws a canvas in `onMount`,
every data view fetches in `onMount`, `App.svelte` shows a `Loading…`
placeholder until session-check resolves), the release pipeline would need
a second build target, and — the deciding factor — `#0019`'s token
substitution, cache, and `Invalidate()` path already do exactly the work
this needs.

**Shape.** `web/index.html` (and the `web/dist/index.html` placeholder)
gained one more token, `tokenBody` (`%%OC_BODY%%`), substituted inside
`<div id="app">…</div>` the same way the `<head>` tokens are substituted —
unescaped, like `tokenJSONLD`, because the value is already a complete,
contextually-escaped HTML fragment (see below), not raw text. For a route
with content, the substituted value is a `<header>` with the site nav, then
a `<main id="main-content">` holding one `<h1>` and the route's own body.
For every other route (private/token-bearing routes, an unknown path, a
draft workshop, a withheld/unsent archive entry) the substituted value is
`""`, so the served HTML is byte-for-byte what it was before this issue.

A later token, `tokenBuild` (`%%OC_BUILD%%`, `#0715`), fills
`<meta name="oc-build">` with the running build id (`<version>+<commit>`,
set once by `(*Site).SetBuildID`). It is HTML-escaped and empty until set.
The SPA's version check compares it with `GET /api/version`; see
`docs/frontend.md`'s "Version check" section.

**Never coexists with the SPA.** Svelte 5's `mount()` *appends* to its
target rather than replacing it, so the server's fallback nodes would
duplicate once Svelte mounts, unless cleared first. `web/src/lib/mountTarget.ts`'s
`prepareMountTarget()` empties `#app` synchronously, immediately before
`web/src/main.ts` calls `mount()` — the server's nodes are gone before
Svelte creates its first one, so the fallback and the real view never share
the DOM or the accessibility tree at any point, and a screen reader can
never encounter either one twice. The fallback's `<h1>` deliberately
carries no `tabindex` — `App.svelte`'s `#0238` focus effect and `#0517`'s
styling both key off `h1[tabindex="-1"]`, so the fallback heading can never
become a spurious focus target even if it somehow survived past mount.

**Where the content lives:** `internal/seo/fallback.go`. `staticPageCopy`
holds the `/`, `/about`, `/privacy`, and `/subscribe` copy — a deliberate
first-slice cut for `/about` and `/privacy` (the intro paragraph and a
couple of sections, not the whole page) — plus the `/events` and
`/archive` index headings/ledes/empty-state strings, all copied verbatim
from the corresponding `.svelte` view with `{APP_NAME}` expanded and inline
`<strong>` dropped. `/events` and `/archive` build their lists from the
same `WorkshopSource`/`ArchiveSource` this package already reads for meta
tags, mirroring `internal/workshops/store.go`'s `ListVisible` exactly for
filtering and order. A workshop or archive detail page's body goes through
`mailing.RenderMarkdownPageHTML` — the *same* call the JSON API makes
(`renderWorkshopBodyHTML`, `PublicArchiveHandler.GetBySlug`), so the two can
never diverge. It shares `RenderMarkdownHTML`'s `campaignMarkdown` instance
(same safe mode, same image stripping) but demotes every heading one level,
capped at `<h6>` — this body renders under the page's own subject/title
`<h1>`, so a campaign or workshop body starting with a Markdown `# Heading`
must not itself become a second `<h1>` (`#0519`'s review). Email keeps
`RenderMarkdownHTML` unchanged, since a sent message has no competing `<h1>`.
One `html/template` set (`pageTemplate`, parsed once at
package init) produces every page; every substituted value goes through its
contextual escaping (text, or a URL inside an `href="…"`), except the
rendered Markdown body, which is already-sanitized HTML from goldmark's
safe mode — the sole `template.HTML` conversion in the file.

**A source error never blanks the heading.** `renderPage` returns
`cacheable=false` when a `WorkshopSource`/`ArchiveSource` read or a
`RenderMarkdownPageHTML` call fails; the `<h1>`, nav, and (for an index) empty
list still render, and `Render` (`seo.go`) skips storing that degraded body
so the very next request — still within the TTL — sees a recovered source's
real content, with no `Invalidate` call needed.

**Caching and invalidation need no new mechanism.** The fallback lives
inside the same cached rendered bytes the meta tags do, so `Renderer.Invalidate`
clears it on the exact call that already clears the sitemap. A withheld
`/archive/{slug}` (or an unpublished workshop slug) drops its body
immediately, without waiting for `Invalidate`: `resolve` re-runs on every
request, and once the entry no longer qualifies, the request moves to the
shared fallback bucket, whose page content is the zero value. An *index*
page (`/events`, `/archive`) is cached under its one static key, so a
mutation there needs the ordinary `Invalidate` call (or the 60s TTL) to be
reflected — the same bound the sitemap already has.

**Archive dates are Pacific, not UTC.** `ArchiveEntry.ArchivedAt` carries the
full RFC 3339 UTC timestamp (`UpdatedAt` stays a bare UTC calendar date, used
only for the sitemap's `<lastmod>`), and `archiveDateLabel` formats it in
`America/Los_Angeles` — the same zone `web/src/lib/archive.ts`'s
`formatArchivedDate` resolves to for a Pacific viewer via `toLocaleDateString`.
A campaign archived at `2026-09-13T01:18:11Z` (evening of Sep 12 in San
Francisco) shows `Sep 12, 2026` on both `/archive` and `/archive/{slug}` — the
fallback and the mounted SPA agree on the same calendar day rather than the
fallback showing the UTC date and the SPA changing it on mount.

**Scope: one slice.** This covered acceptance criteria 1–7 and 9 of `#0519`
— one `<h1>` per public route, full archive/workshop text, plain nav links,
nothing on private routes, escaping, caching, invalidation. The follow-ups
it deliberately cut have since landed: full static copy for
`/about`/`/privacy` from one shared source (`#0520`), the `Loading…` flash
removed for public routes (`#0521`), 410/404 status codes for a
withheld/unknown archive and workshop page (`#0522` — including the
workshops decision, same fix, recorded there), Home's "Next up" list
(`#0523`), and workshop `signup_url` in raw HTML (`#0524`).

## Per-workshop Open Graph card (`#0273`)

Before `#0273`, a workshop without a `cover_image` shared the single
generic `og-default.png` — every such workshop looked identical when
shared. `Site.WorkshopCardHandler` now generates a distinct 1200×630 PNG
per eligible workshop, server-side, at request time.

- **Route**: `GET /events/{slug}/og.png` and, for posts already published,
  `GET /workshops/{slug}/og.png` (same handler and cache), registered in
  `cmd/opencircuit/main.go`'s `mountAndServe` as its own pattern, more
  specific than the `GET /` SPA catch-all — no change to
  `internal/handlers/routes.go`'s workshop-detail pattern was needed,
  since it doesn't match a path with a second segment.
- **Eligibility**: `Status == WorkshopPublished && Published` — the exact
  predicate `workshopRouteMeta`'s own `og:image` branch uses on the
  workshop it already fetched, so the two structurally cannot drift apart.
  A canceled workshop keeps the generic fallback (below) and 404s at this
  route rather than serving a generic PNG under a workshop-specific URL,
  which would itself leak the slug's existence; the same 404 applies to a
  draft or unknown slug.
- **`cover_image` still wins.** When a workshop has one set, it is served
  unchanged; the generated card is only the fallback for a workshop that
  doesn't.
- **Rendering**: `golang.org/x/image/font/opentype` draws the workshop's
  title (Archivo 800, shrunk through a descending size ladder then
  greedily word-wrapped to at most 3 lines, ellipsized if it still
  overflows), an optional "date · venue" line (JetBrains Mono, omitted
  entirely if neither is set), and a fixed `$ opencircuitsf.com` line,
  composited onto a pre-rendered base image (dark ground, tinted logo
  mark, one rule) embedded from `internal/seo/cardassets/`. The title
  block is vertically centered within its band rather than pinned to a
  fixed offset, so a workshop with no date/venue doesn't leave an empty
  band through the card's middle.
- **Pacific time, zone-labeled.** The date/venue line renders in
  `America/Los_Angeles` with the zone abbreviation shown (`Jan 2, 2026,
  6:00 PM PDT`/`PST`, as the instant falls) — a deliberate second-review
  correction (`#0273`'s bounce) from an initial UTC rendering. The
  workshops this card advertises are physical, in-person Bay Area events,
  and there is no viewer request to key a timezone off in the first
  place: this handler is fetched by unfurler crawlers, not browsers. This
  mirrors `#0144`'s identical ruling for the workshop-announcement email
  body, rather than inventing a second answer to the same question.
- **Regenerating the embedded assets**: `assets/og/build-card-fonts.py`
  (converts the project's self-hosted `.woff2` faces to the static TTFs
  `golang.org/x/image/font/sfnt` requires) and
  `assets/og/build-card-base.py` (the base card PNG). Both write into
  `internal/seo/cardassets/`, since `//go:embed` cannot read a path
  outside its own package.
- **Caching**: an in-memory cache keyed by slug, cleared by
  `Site.Invalidate` alongside the other two caches. Served with
  `Cache-Control: public, max-age=3600`, a strong `ETag`
  (SHA-256 of the PNG bytes), and `304` on a matching `If-None-Match`.

## Guide unfurl images (`#0709`)

A guide's `og:image` is `/guides/{slug}/og.png`. When a hand-made image exists
at `internal/seo/cardassets/guides/<slug>.png`, that URL serves it (and so does
`Site.GuideCard`, the Bluesky post thumbnail); otherwise it serves the
generated title card. Images can land one at a time.

- Each image must be a **1200×630 PNG of at most 1,000,000 bytes** (Bluesky's
  thumbnail limit) named for a catalog slug. The images are embedded, and the
  loader panics at startup on a violation; `TestGuideArt_EmbeddedSetIsValid`
  catches it first.
- With art present, `og:image` carries `?v=` plus the first 8 hex digits of the
  image's SHA-256, so previews cached by URL pick up new or replaced art.
- The generator prompts, plus the crop and compress recipe, are in
  `assets/og/guides/PROMPTS.md`. `TestGuidePromptsCoverCatalog` fails when a
  catalog guide has no `### <slug>` section there, so **a new guide needs a
  prompt section** naming its output path.

## Guide card thumbnails (`#0710`)

Each card on `/guides` shows `GET /guides/{slug}/thumb.jpg`
(`Site.GuideThumbHandler`, `internal/seo/guidethumb.go`): a 640×336 JPEG at
quality 80, scaled from exactly the bytes `og.png` serves, so a guide without
art shows its generated title card. Each thumbnail is made on first request
and held in memory (about 605 KB for all 43); there is nothing to regenerate
when art changes. Same `Cache-Control`/`ETag`/`304` handling as `og.png`, and
no `?v=`, since browsers revalidate. `TestGuideThumb_EmbeddedSetWeight` holds
each under 40,000 bytes. The SPA renders it as a lazy `<img alt="">` with
fixed width and height, so the grid does not shift.

## Client-side navigation (`#0711`)

The server-rendered head is correct on first load. A client-side navigation
does not fetch HTML, so Safari's share sheet (Messages, Notes, AirDrop), which
reads the open tab's live DOM, used to share the first page's card. On every
navigation after the first, `web/src/lib/pageMeta.ts` calls
`GET /api/page-meta?path=<pathname>` (`internal/seo/pagemeta.go`) and writes
the result into `description`, `og:*`, `twitter:*` and `link rel=canonical`
(adding or removing the link). The endpoint runs the same `Renderer.resolve`
as the HTML, so `og:image` keeps its `?v=` suffix, and
`TestPageMeta_MatchesRenderedHead` pins it field by field against the parsed
rendered head. Only the pathname is sent, never a token-bearing query string;
a stale response is dropped by a sequence number, and a failed fetch leaves
the head as it was. JSON-LD is not refreshed: share sheets do not read it and
crawlers fetch fresh HTML.

## Events calendar feed (`#0732`)

`GET /events.ics` (`internal/handlers/public_events_ics.go`, written by
`internal/ical`) serves upcoming events as `text/calendar; charset=utf-8`
with `Cache-Control: public, max-age=300`. It reads the same
`ListVisible` upcoming slice as `GET /api/workshops`, re-applies the
detail page's published check so drafts never appear, and skips events
with no start time. Each `VEVENT` has `UID:event-<id>@<host>`, times with
`TZID=America/Los_Angeles` plus one `VTIMEZONE`, a `URL` to the canonical
`/events/<slug>`, and a plain-text `DESCRIPTION` (the summary, then the
URL). A canceled event that is still listed gets `STATUS:CANCELLED`. There is
no `DTEND` when `ends_at` is unset. The shared SPA head links it with
`<link rel="alternate" type="text/calendar">` next to the Atom feed, and
`middleware.Compress` gzips it. In `STORAGE=json` dev mode the route is absent,
the same as `/api/workshops`.

## Posts feed (`#0749`)

`GET /feed.xml` (`internal/seo/postsfeed.go`) is an Atom feed of every sent
social post, built from `internal/feed` (`#0744`). It is separate from the
newsletter's `/archive/feed.xml` and reuses that feed's Atom structs in
`internal/seo/feed.go`. Each entry's id is `<base>/feed#<public id>`, the
same anchor the `/feed` page uses. The main link is the post's direct URL
(the event, guide or note link), or its first permalink when a note has no
link. Then there is one `<link rel="related" title="Bluesky">` (or
`Mastodon`) per public permalink. Discord has none and is skipped. Entries
are capped at 20, newest first, and carry only title, time and text: no
hashtags, images, short links or UTM tags. The body is cached for 60 s and
cleared by `Site.Invalidate`, and the response sends
`Cache-Control: public, max-age=60`. Under `STORAGE=json` the source is nil,
so the route serves a valid empty feed, the same as the archive feed there.

## Deliberate limits

These are settled decisions, not gaps waiting to be closed. A doc that
lists only capabilities invites someone to "fix" a choice that was made on
purpose — read the linked issue before reopening any of these.

- **The posts feed's discovery link is a static literal (`#0749`).** Like
  the archive feed's, it sits in `web/index.html` and the tracked
  `web/dist/index.html` placeholder, so every page advertises it whether or
  not there are posts yet.

- **No cover-image upload endpoint in v1 (`#0153`).** `cover_image` is
  path-or-URL text entry, validated as an absolute same-origin path with
  no control characters — an admin can only reference an image someone has
  already put on the server by some other means (in practice, a commit and
  a deploy). Decided against an upload endpoint because the volume doesn't
  justify the surface (content-type sniffing, path traversal, size
  limits, collision handling, orphan pruning, for a field set a handful
  of times a month), it would be the first mutable-data directory in a
  deploy model that is otherwise `//go:embed` plus Postgres, and AWS
  storage wasn't available to choose blind at the time. Revisit if `#0232`
  (making the platform usable as a dependency) lands — a downstream
  consumer can't commit an image into *this* repository's `assets/`.
- **A canceled workshop's card and sitemap presence stay generic
  (`#0135`).** `#0051`'s reviewer ruled that canceled workshops must never
  appear in the sitemap or carry their own unfurled OG card — independent
  of the public workshop *index*'s own visibility rule, which `#0135`
  separately widened to include canceled workshops so a bookmarking
  visitor isn't told a canceled workshop silently vanished. `internal/seo`
  was deliberately left alone by that change: a canceled workshop's
  `<title>`/`og:*` tags fall back to the generic site metadata, and it is
  excluded from `sitemap.xml`, even though (see `## Event JSON-LD` above)
  its schema.org `Event` block is real and workshop-specific.
- **`og:type` stays `website` for workshop pages, not `article`
  (`#0273`).** Open Graph has no `event` type, so the real choice was
  between `website` and `article`. `article` was rejected: it means
  editorial written content, and the field it would unlock,
  `article:published_time`, is a *publication* timestamp — not the event
  date a shared workshop link actually needs to convey. The event
  semantics already live correctly in the schema.org `Event` JSON-LD
  above, and the date/venue a reader needs is rendered directly into the
  card image itself, so `og:type` has nothing left to add.
  `/archive/{slug}` pages keep `og:type: article`, correctly — those pages
  really are articles.

## Template conventions (`#0534`)

`web/index.html` carries **no HTML comments**. It used to carry one beside
every token and static element; they survived every build into the bytes
each visitor receives, publishing internal issue numbers and document
references to anyone viewing source, adding bytes to every page, and twice
fooling tooling here (a regex hunting a tag found the one inside a comment
while #0064's CSP hash was computed, and a naive heading count found two
headings on every page during #0519's review). The explanations were moved
here and into the doc comments beside the token constants in `seo.go`, not
deleted; the strip happens by removal at the source, not by a build step —
there is no comment-stripping machinery in the build.

`internal/seo`'s `TestSourceTemplate_CarriesNoHTMLComments` fails if a
developer comment reappears in the template. Two exceptions are deliberate
and live outside that rule:

- **`web/dist/index.html`'s "MINIMAL PLACEHOLDER" marker comment stays.**
  #0141's `TestDistIndexPlaceholder` pins its presence — it is exactly what
  distinguishes the committed placeholder from real build output — and the
  placeholder never ships: `npm run build` rewrites the file before
  anything serves it.
- **The JavaScript comments inside the bootstrap `<script>` stay.** They
  are part of the script's bytes, not markup, and stripping them would
  change the CSP `script-src` hash pinned in
  `deploy/apache/opencircuitsf.com.conf`. Never reformat that script.

What the removed comments said, now recorded once here:

- **The token mechanism itself** is the "Per-route meta injection" section
  above: `internal/seo` loads the *built* file at startup and substitutes
  per request path, because social crawlers fetch raw HTML and never
  execute the SPA bundle. If you see a raw, unsubstituted `%%OC_*%%`
  placeholder in a browser tab, you are looking at `vite`/`vite preview`
  output directly (dev mode) rather than through the Go server that
  performs the substitution — use `./scripts/dev.sh --built`.
- **`og:site_name`, and the static-vs-token split generally:** the site
  name never varies by route, so a token (and its substitution surface,
  and a guard entry) would buy nothing for a constant. The same reasoning
  covers the Atom feed link below.
- **`twitter:title`/`twitter:description`** mirror `og:title`/
  `og:description` at substitution time rather than being independent
  fields, so there is one thing to keep correct per route, not two that
  could drift; `twitter:image` is deliberately absent — Twitter/X falls
  back to `og:image`, and a second copy of the same URL is one more thing
  to drift. (Both are in "Per-route meta injection" above.)
- **The `CANONICAL` token** — whole element or empty string, never pointing
  at a non-public page — is documented in "Per-route meta injection".
- **The JSON-LD token's no-re-escaping rule** is documented in "Per-route
  meta injection" and in `jsonld.go`'s own doc comments.
- **The body token** and the mount-time clearing that keeps it from
  coexisting with the SPA are documented in "Server-rendered fallback
  content" and `internal/seo/fallback.go`'s package doc comment.
- **The Atom feed discovery link** (`#0531`) is a static literal, not a
  token: every public page carries the same link, root-relative so it
  resolves correctly from any route, the same way the favicons and
  `og:site_name` are constants rather than per-route values.
- **The favicon links' `?v=` query is a cache-buster** (`favicon-32.png?v=1`,
  `apple-touch-icon.png?v=4`): browsers cache favicons very aggressively
  and will otherwise keep painting a previously-cached icon (e.g.
  ShortLinks' old white-line one, replaced in `#0018`). Bump the version on
  change. The SVG favicon is currentColor-free and self-switches light/dark
  via its own internal `prefers-color-scheme`, so it works before app.css
  loads; `favicon-32.png` is the raster fallback for browsers without SVG
  favicon support. See docs/frontend.md for the file:// mask restriction
  that affects the header logo (not these `<link>` icons, which are plain
  `<img>`-equivalent references and work under file:// too).

## Where to look

| Concern | File |
|---|---|
| Meta tag injection, route resolution, caching | `internal/seo/seo.go` |
| `Site` wiring: middleware, sitemap/robots/card handlers, `Invalidate` | `internal/seo/site.go` |
| schema.org `Event` JSON-LD | `internal/seo/jsonld.go` |
| `sitemap.xml` | `internal/seo/sitemap.go` |
| `robots.txt` | `internal/seo/robots.go` |
| `llms.txt` (`#0757`) | `internal/seo/llmstxt.go` |
| Per-workshop OG card rendering (`#0273`) | `internal/seo/card.go` |
| Embedded card fonts and base image | `internal/seo/cardassets/` |
| `WorkshopSource`/`Workshop` shape | `internal/seo/workshop.go` |
| `ArchiveSource`/`ArchiveEntry` shape | `internal/seo/archive.go` |
| Card asset regeneration scripts | `assets/og/build-card-fonts.py`, `assets/og/build-card-base.py` |
| Route wiring (`GET /sitemap.xml`, `/robots.txt`, `/events/{slug}/og.png`, `GET /`) | `cmd/opencircuit/main.go`'s `mountAndServe` |
| Plain SPA catch-all `Site.Middleware` wraps | `internal/handlers/static.go` (`SPAHandler`) |
| `%%OC_*%%` placeholder markers | `web/index.html` |
| `IsKnownRoute`/`WorkshopDetailSlug`/`ArchiveDetailSlug` | `internal/handlers/routes.go` |

## PRD §7.4's correction

`PRD.md` §7.4 used to describe the pre-implementation plan almost verbatim,
unchanged since before the subsystem was built. As of `#0422` (2026-09-04)
it no longer does. For the historical record, the six divergences that
existed until then, all re-derived against the code in that pass rather
than assumed from this file:

- it omitted `/archive/{slug}` and `ArchiveSource` entirely (`#0123`);
- it omitted `twitter:title`/`twitter:description` and the JSON-LD token
  (`#0055`, `#0273`);
- it said the cache is keyed "per path" — that was the design `#0073`
  found and fixed; the real cache is keyed by resolved bucket, specifically
  to avoid unbounded growth from distinct nonexistent paths;
- it said invalidation happens "on workshop mutation" only — `#0319`
  widened that to the admin archive toggle and the send worker's
  archive-publish transition;
- it didn't mention `#0273`'s per-workshop card generation, its route, or
  its `og:type` decision at all; and
- it listed `GET /favicon.svg` as something this subsystem serves, which
  (see `## Sitemap and robots.txt` above) it doesn't.

§7.4 is now a short, accurate summary of the same facts this file covers in
full — it can drift again as the subsystem changes further, so treat this
file as the fuller reference and re-verify both against `internal/seo`
itself rather than against each other.

## Old `/workshops` URLs (`#0614`)

`/workshops` and `/workshops/{slug}` are permanent redirects, because they are
already in sent email, flyers, short links and published posts.
`internal/handlers/legacy_workshop_redirects.go` sends `/workshops` to
`/events?type=workshop` and `/workshops/{slug}` to `/events/{slug}`, keeping the
query string. It does no store lookup, so it cannot reveal whether a draft
exists. `web/src/lib/router.ts`'s `legacyRedirectTarget` does the same for
client-side navigation. The filter query is client-side only, so a filtered
URL's canonical is `/events` and none goes in the sitemap.
