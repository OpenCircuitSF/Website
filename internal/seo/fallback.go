package seo

// #0519: server-rendered fallback content substituted into tokenBody, next
// to #0019's meta injection. See seo.go's tokenBody doc comment for what
// problem this solves (a crawler that never executes JavaScript sees zero
// <h1> tags and an empty body) and this file's own doc comments below for
// the design. web/src/lib/mountTarget.ts's prepareMountTarget is the other
// half: it clears #app before Svelte's mount() appends the real view, so
// this fallback and the SPA's own rendering never coexist in the DOM.
//
// Scope (issue #0519's plan): a first slice. #0520 lifted its largest cut
// -- /about and /privacy now serve their FULL page text from one shared
// source (staticpages.go); the home page's "Next up" list is #0523; a
// workshop's sign-up link is #0524. A withheld/draft/unknown/private/token
// route still gets nothing (the empty string, same as today).

import (
	"bytes"
	"context"
	"html/template"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	// Loads the IANA timezone database into the binary so
	// America/Los_Angeles resolves regardless of the host's own zoneinfo --
	// the production binary is cross-compiled with CGO off (AGENTS.md §7),
	// so it cannot rely on the box's /usr/share/zoneinfo the way a locally
	// built binary can.
	_ "time/tzdata"

	"github.com/brennanMKE/OpenCircuitSF/internal/handlers"
	"github.com/brennanMKE/OpenCircuitSF/internal/mailing"

	"github.com/brennanMKE/OpenCircuitSF/internal/feed"
	"github.com/brennanMKE/OpenCircuitSF/internal/guides"
)

// pageKind is which shape of fallback content a route gets. Zero value
// (pageNone) is "no fallback content" -- every private, token-bearing,
// draft/withheld, or unknown route (RouteMeta.page's zero value, since
// defaultFallbackMeta/defaultNotFoundMeta never set it).
type pageKind int

const (
	pageNone pageKind = iota
	pageStatic
	pageHome
	pageWorkshopsIndex
	pageArchiveIndex
	pageWorkshop
	pageArchiveEntry
	pageGuidesIndex
	pageGuide
	pageFeedIndex
)

// pageContent is what renderPage needs to build one route's fallback body.
// Plain data, comparable -- deliberately not a func field, so a RouteMeta
// value (which embeds this) stays a plain, comparable struct too.
type pageContent struct {
	kind     pageKind
	path     string // set for pageStatic, keys staticPageCopy/staticPages
	workshop Workshop
	archive  ArchiveEntry
	guide    string // set for pageGuide: the guide's slug (internal/guides)
}

// copyBlock is one paragraph or subheading of static page copy.
type copyBlock struct {
	Heading bool
	Text    string
}

// staticCopy is one static route's fallback content: the source .svelte
// file this was copied from (read by fallback_copy_guard_test.go's drift
// guard), the page's <h1>, and its body blocks.
type staticCopy struct {
	Source string
	H1     string
	Blocks []copyBlock
}

// Static-route copy (#0519's plan §3). "Verbatim" means the exact bytes,
// copied from each component with {APP_NAME} expanded to "Open Circuit SF"
// and inline <strong> tags dropped -- fallback_copy_guard_test.go's
// TestStaticFallbackCopyMatchesSvelteViews proves this table hasn't drifted
// from the .svelte sources it names, normalizing each source file the same
// way before comparing. (The /about and /privacy pages left this table at
// #0520 -- see the note inside the map below.)
//
// /events, /archive and /feed (#0747) are NOT pageStatic routes (they're
// pageWorkshopsIndex/pageArchiveIndex/pageFeedIndex, built from live store
// data below),
// but their static headings/ledes/empty-state strings are entered here too
// so the same drift guard covers them -- renderWorkshopsIndexPage and
// renderArchiveIndexPage reference these same map entries directly rather
// than a second, driftable copy of the same strings.
var staticPageCopy = map[string]staticCopy{
	"/": {
		Source: "web/src/views/Home.svelte",
		H1:     "Hands-on electronics workshops",
		Blocks: []copyBlock{
			{Heading: true, Text: "What this is"},
			{Text: `Open Circuit SF is a San Francisco group running hands-on electronics workshops — soldering, microcontrollers, homelab, home automation, and whatever the room wants to build next.`},
			{Text: `We are deliberately venue-independent. A workshop might run in a makerspace, a co-working room, or somebody's garage. Bring curiosity; we bring the tools.`},
		},
	},
	// /about and /privacy are deliberately NOT entries here anymore (#0520):
	// their full page text has ONE source, web/src/content/about.json and
	// privacy.json, loaded at package init in staticpages.go and consumed by
	// both the server renderer and the SPA -- so there is no hand-typed copy
	// in this table to keep in step by a guard, which was exactly the
	// arrangement #0520 removed.
	"/subscribe": {
		Source: "web/src/views/Subscribe.svelte",
		H1:     "Subscribe",
		Blocks: []copyBlock{
			{Text: `Get notified about new events. Pick the topics you care about — nothing else.`},
		},
	},
	"/events": {
		Source: "web/src/views/WorkshopsIndex.svelte",
		H1:     workshopsH1,
		Blocks: []copyBlock{
			{Heading: true, Text: workshopsUpcomingH2},
			{Text: workshopsUpcomingEmpty},
			{Heading: true, Text: workshopsPastH2},
			{Text: workshopsPastEmpty},
		},
	},
	"/guides": {
		Source: "web/src/views/GuidesIndex.svelte",
		H1:     guidesH1,
		Blocks: []copyBlock{
			{Text: guidesLede},
			{Heading: true, Text: guidesWorkshopH2},
			{Text: guidesWorkshopLede},
		},
	},
	"/feed": {
		Source: "web/src/views/FeedIndex.svelte",
		H1:     feedH1,
		Blocks: []copyBlock{
			{Text: feedLede},
			{Text: feedEmpty},
		},
	},
	"/archive": {
		Source: "web/src/views/ArchiveIndex.svelte",
		H1:     archiveH1,
		Blocks: []copyBlock{
			{Text: archiveLede},
			{Text: archiveEmpty},
		},
	},
}

// Named constants (rather than literals inline above and again in the
// render functions below) so staticPageCopy's guarded table and the actual
// rendered output are provably the same bytes, not two hand-kept copies.
// Named constants (rather than literals inline above and again in the
// render functions below) so staticPageCopy's guarded table and the actual
// rendered output are provably the same bytes, not two hand-kept copies.
//
// homeNextUpH2/homeNextUpEmpty (#0523) are Home.svelte's own "Next up"
// section strings, and homeSeeAll/homeReadArchive are its note-line link
// labels -- TestHomeNextUpCopyMatchesSvelteView proves they haven't drifted
// from web/src/views/Home.svelte, the same normalization the staticPageCopy
// guard uses.
const (
	workshopsH1            = "Events"
	workshopsUpcomingH2    = "Upcoming"
	workshopsUpcomingEmpty = `Nothing scheduled yet — subscribe and we'll email you the moment a new event is announced.`
	workshopsPastH2        = "Past events"
	workshopsPastEmpty     = `No past events yet — this group is just getting started.`

	archiveH1    = "Archive"
	archiveLede  = `Past emails from Open Circuit SF.`
	archiveEmpty = `Nothing archived yet — subscribe and we'll email you the moment there's something to read.`

	// #0747: web/src/views/FeedIndex.svelte's own copy.
	feedH1       = "The Feed"
	feedLede     = `What we've posted lately. The same posts go out on Bluesky and Mastodon; follow there, or read here.`
	feedEmpty    = `Nothing posted yet. New event announcements, guides and notes will show up here.`
	feedXMLLabel = "feed.xml"

	// feedPageSize is FeedIndex.svelte's first page (web/src/lib/feedPage.ts's
	// FEED_PAGE_SIZE): the server HTML lists the same first page.
	feedPageSize = 20

	// #0656: web/src/views/GuidesIndex.svelte's own copy.
	guidesH1           = "Guides"
	guidesLede         = `Short, hands-on explainers. Each one is a single idea with something to press, drag or break. A few minutes each, no experience needed.`
	guidesWorkshopH2   = "Workshop guides"
	guidesWorkshopLede = "Step-by-step companions to our in-person workshops."
	guidesSeeAll       = "See all guides"

	// #0662: the end of every guide page (web/src/lib/GuideEnd.svelte).
	// TestGuideEndFallbackCopyMatchesSvelte checks each is in that file.
	guideEndEventsH2   = "Upcoming events"
	guideEndEventsLink = "See all events"
	guideEndSignupH2   = "Get the newsletter"
	guideEndSignupLede = "New guides and upcoming workshops by email. Pick the topics you want, and unsubscribe any time."

	homeNextUpH2    = "Next up"
	homeNextUpEmpty = `Nothing scheduled yet — check back soon, or subscribe below.`
	homeSeeAll      = "See all events"
	homeReadArchive = "Read the archive"

	// #0748: Home.svelte's "Latest from the feed" strip.
	// TestHomeFeedCopyMatchesSvelteView checks both strings are in Home.svelte.
	homeFeedH2  = "Latest from the feed"
	homeFeedAll = "all posts"

	// homeFeedShow and homeFeedFetch mirror web/src/lib/homeFeed.ts's
	// HOME_FEED_SHOW and HOME_FEED_FETCH: the server HTML selects the same
	// posts as the SPA.
	homeFeedShow  = 3
	homeFeedFetch = 12

	// nextUpLimit is Home.svelte's own cap on the "Next up" list
	// (web/src/lib/workshops.ts's NEXT_UP_LIMIT, #0015): the server HTML
	// and the SPA must select and order the same workshops
	// (#0523 criterion 1). Mirrored, not imported -- two languages -- and
	// pinned by TestHomeNextUpMatchesNextWorkshops.
	nextUpLimit = 3
)

// navLink is one entry in the site nav rendered into every fallback page's
// <header>. fallbackNavCoversHeaderNav (fallback_copy_guard_test.go) proves
// this list is a subset of Header.svelte's own NAV_LINKS plus the handful
// of routes only Footer.svelte links (Home via the brand link, Archive,
// Privacy policy) -- so the fallback nav is never missing a link a real
// visitor can already reach.
type navLink struct {
	Href  string
	Label string
}

// fallbackNav is the nav rendered on every public fallback page (#0519's
// plan §2). Fixed order, independent of $currentRoute -- the fallback has
// no client-side router, so there is no "active route" to mark; every
// visible route is a plain link.
var fallbackNav = []navLink{
	{"/", "Home"},
	{"/events", "Events"},
	{"/guides", "Guides"},
	{"/feed", "Feed"},
	{"/about", "About"},
	{"/subscribe", "Subscribe"},
	{"/archive", "Archive"},
	{"/docs", "Docs"},
	{"/privacy", "Privacy policy"},
}

// workshopListItem is one row of the /events index's Upcoming or Past
// list.
type workshopListItem struct {
	Slug    string
	Title   string
	Meta    string // date label + location label, "Canceled · " prefixed when canceled
	Summary string
}

// guideListItem is one guide link on the /guides fallback page (#0656).
type guideListItem struct {
	Href  string
	Title string
	Hook  string
}

// feedListItem is one post on the /feed fallback page (#0747).
type feedListItem struct {
	ID        string // the post's public id, also its anchor
	Kind      string // event, guide or note
	DateAttr  string // RFC 3339, for <time datetime>
	DateLabel string // "Mon, Jan 2, 2006, 3:04 PM" in America/Los_Angeles
	Text      string
	LinkURL   string // "" when the post has no link
	LinkTitle string
	ImageURL  string // a note's picture (#0780), "" when none
	ImageAlt  string
	Channels  []navLink // only channels with a public URL, in order
}

// archiveListItem is one row of the /archive index.
type archiveListItem struct {
	Slug    string
	Subject string
	// DateAttr is ArchiveEntry.ArchivedAt (a full RFC 3339 UTC timestamp),
	// verbatim, for <time datetime="...">. Deliberately NOT UpdatedAt
	// (#0519): UpdatedAt is a bare UTC calendar date for Sitemap's
	// <lastmod>, which would show the wrong calendar day for a campaign
	// archived after ~5pm Pacific -- see archiveDateLabel's own doc comment.
	DateAttr  string
	DateLabel string // "Jan 2, 2006", in America/Los_Angeles -- see archiveDateLabel
	Preheader string
}

// pageTemplateData is pageTemplate's single input shape. Kind selects which
// branch of the template renders; only the fields that kind actually uses
// are populated by renderPage's callers below -- the zero value of every
// other field (empty string/nil slice/false) is never referenced by a
// branch it doesn't belong to.
type pageTemplateData struct {
	Nav []navLink
	H1  string
	// Kind is a small string tag ("static", "workshopsIndex",
	// "archiveIndex", "workshop", "archiveEntry"), not the pageKind int
	// itself -- html/template's `eq` compares its arguments' dynamic types
	// too, and a plain string tag keeps the template text readable without
	// exporting pageKind's own int constants for template use.
	Kind string

	// pageStatic
	Blocks []copyBlock

	// pageHome (#0523): the static "/" copy plus the live "Next up" list.
	// The same workshopListItem shape pageWorkshopsIndex renders, so a
	// workshop's server fallback row and its /events row agree.
	NextUpHeading string
	NextUpEmpty   string
	NextUpItems   []workshopListItem
	// SeeAllLabel/ReadArchiveLabel are the note line's two link labels
	// (homeSeeAll/homeReadArchive consts, carried as fields so the template
	// never holds its own copy of user-visible strings).
	SeeAllLabel      string
	ReadArchiveLabel string
	// #0748: the "Latest from the feed" strip; omitted when HomeFeedItems is empty.
	HomeFeedHeading  string
	HomeFeedAllLabel string
	HomeFeedItems    []feedListItem

	// pageStatic's #0520 single-source branch (staticPageData): the full
	// About/Privacy page body, from web/src/content/*.json. Intro blocks
	// render inside the terminal panel beneath the <h1>; Sections render as
	// one <section> each with its own <h2>.
	IntroBlocks []staticBlock
	Sections    []staticSection

	// pageWorkshopsIndex
	UpcomingHeading string
	UpcomingEmpty   string
	UpcomingItems   []workshopListItem
	PastHeading     string
	PastEmpty       string
	PastItems       []workshopListItem

	// pageArchiveIndex
	ArchiveLede  string
	ArchiveEmpty string
	ArchiveItems []archiveListItem

	// pageFeedIndex (#0747)
	FeedLede     string
	FeedEmpty    string
	FeedXMLLabel string
	FeedItems    []feedListItem

	// pageWorkshop
	TypeName      string // the listing's type name (#0614); "" renders no line
	Canceled      bool
	DateLabel     string
	StartsAt      string // raw RFC 3339, for <time datetime="...">
	LocationLines []string
	// SignupHref (#0524) is the workshop's validated external sign-up link,
	// or "" when unset or unsafe -- see safeSignupHref. The template renders
	// it as a plain anchor only when non-empty.
	SignupHref string

	// pageGuidesIndex and pageGuide (#0656)
	GuidesLede         string
	GuideItems         []guideListItem
	GuidesHeading      string
	GuidesWorkshopLede string
	WorkshopGuideItems []guideListItem
	GuideHook          string
	SeeAllGuidesLabel  string
	// #0662: the guide page's events and newsletter sections.
	GuideEventsHeading string
	GuideEventsLink    string
	GuideSignupHeading string
	GuideSignupLede    string

	// pageArchiveEntry
	DateAttr string // ArchiveEntry.ArchivedAt, raw RFC 3339, for <time datetime="...">

	// pageWorkshop and pageArchiveEntry share this: the rendered body.
	// template.HTML is the ONLY escaping exemption in this whole template
	// (see renderMarkdownOrEmpty's doc comment) -- every other field above
	// is a plain string/[]string/[]T and goes through html/template's
	// ordinary contextual escaping (text content, or URL escaping inside
	// the href="{{.Slug}}"-shaped attributes below).
	BodyHTML template.HTML
}

// pageTemplate is parsed once, at package init, from the single source
// below (#0519's plan §4: "One html/template set, parsed once with
// template.Must at package level"). html/template's contextual autoescaping
// means every {{.Field}} substitution is escaped for the context it sits
// in -- text content is HTML-escaped, and a value inside an href="..."
// attribute is escaped as a URL -- which is what makes a slug safe to drop
// straight into an href without a separate escaping step here.
var pageTemplate = template.Must(template.New("nav").Parse(pageTemplateSource))

const pageTemplateSource = `
{{define "nav"}}<header class="app-shell"><nav aria-label="Site"><ul>{{range .Nav}}<li><a href="{{.Href}}">{{.Label}}</a></li>{{end}}</ul></nav></header>{{end}}
{{define "contentBlock"}}{{if eq .Type "p"}}<p{{if .Muted}} class="text-muted"{{end}}>{{if .Strong}}<strong>{{.Strong}}</strong> {{end}}{{.Text}}{{if .Link.Href}}<a href="{{.Link.Href}}">{{.Link.Label}}</a>{{end}}{{.Tail}}</p>{{else if eq .Type "list"}}<ul>{{range .Items}}<li>{{.}}</li>{{end}}</ul>{{else if eq .Type "links"}}<p>{{range $i, $l := .Links}}{{if $i}} · {{end}}<a href="{{$l.Href}}"{{if $l.External}} target="_blank" rel="noopener noreferrer"{{end}}>{{$l.Label}}</a>{{end}}</p>{{else if eq .Type "code"}}<pre tabindex="0" role="region" aria-label="{{.Label}}"><code>{{.Text}}</code></pre>{{end}}{{end}}
{{define "body"}}{{template "nav" .}}<main id="main-content" class="app-shell">
<h1>{{.H1}}</h1>
{{if eq .Kind "static"}}{{range .Blocks}}{{if .Heading}}<h2>{{.Text}}</h2>{{else}}<p>{{.Text}}</p>{{end}}{{end}}
{{else if eq .Kind "content"}}{{range .IntroBlocks}}{{template "contentBlock" .}}{{end}}{{range .Sections}}<section><h2>{{.Heading}}</h2>{{range .Blocks}}{{template "contentBlock" .}}{{end}}</section>{{end}}
{{else if eq .Kind "home"}}{{range .Blocks}}{{if .Heading}}<h2>{{.Text}}</h2>{{else}}<p>{{.Text}}</p>{{end}}{{end}}<section><h2>{{.NextUpHeading}}</h2>{{if .NextUpItems}}<ul>{{range .NextUpItems}}<li><a href="/events/{{.Slug}}">{{.Title}}</a> — {{.Meta}}{{if .Summary}}<p>{{.Summary}}</p>{{end}}</li>{{end}}</ul>{{else}}<p>{{.NextUpEmpty}}</p>{{end}}<p><a href="/events">{{.SeeAllLabel}}</a> · <a href="/archive">{{.ReadArchiveLabel}}</a></p></section>{{if .HomeFeedItems}}<section><h2>{{.HomeFeedHeading}}</h2><ul>{{range .HomeFeedItems}}<li><p>[{{.Kind}}] <time datetime="{{.DateAttr}}">{{.DateLabel}}</time></p><p>{{.Text}}</p>{{if .Channels}}<p>{{range $i, $c := .Channels}}{{if $i}} · {{end}}<a href="{{$c.Href}}" rel="noopener noreferrer">{{$c.Label}}</a>{{end}}</p>{{end}}</li>{{end}}</ul><p><a href="/feed">{{.HomeFeedAllLabel}} →</a></p></section>{{end}}
{{else if eq .Kind "workshopsIndex"}}<h2>{{.UpcomingHeading}}</h2>{{if .UpcomingItems}}<ul>{{range .UpcomingItems}}<li><a href="/events/{{.Slug}}">{{.Title}}</a><br>{{.Meta}}{{if .Summary}}<p>{{.Summary}}</p>{{end}}</li>{{end}}</ul>{{else}}<p>{{.UpcomingEmpty}}</p>{{end}}
<h2>{{.PastHeading}}</h2>{{if .PastItems}}<ul>{{range .PastItems}}<li><a href="/events/{{.Slug}}">{{.Title}}</a><br>{{.Meta}}{{if .Summary}}<p>{{.Summary}}</p>{{end}}</li>{{end}}</ul>{{else}}<p>{{.PastEmpty}}</p>{{end}}
{{else if eq .Kind "archiveIndex"}}<p>{{.ArchiveLede}}</p>{{if .ArchiveItems}}<ul>{{range .ArchiveItems}}<li><a href="/archive/{{.Slug}}">{{.Subject}}</a> <time datetime="{{.DateAttr}}">{{.DateLabel}}</time>{{if .Preheader}}<p>{{.Preheader}}</p>{{end}}</li>{{end}}</ul>{{else}}<p>{{.ArchiveEmpty}}</p>{{end}}
{{else if eq .Kind "feedIndex"}}<p>{{.FeedLede}}</p><p><a href="/feed.xml">{{.FeedXMLLabel}}</a></p>{{if .FeedItems}}<ul>{{range .FeedItems}}<li id="{{.ID}}"><p>[{{.Kind}}] <time datetime="{{.DateAttr}}">{{.DateLabel}}</time></p><p>{{.Text}}</p>{{if .ImageURL}}<p><img src="{{.ImageURL}}" alt="{{.ImageAlt}}" loading="lazy"></p>{{end}}{{if .LinkURL}}<p><a href="{{.LinkURL}}">{{.LinkTitle}}</a></p>{{end}}{{if .Channels}}<p>{{range $i, $c := .Channels}}{{if $i}} · {{end}}<a href="{{$c.Href}}" rel="noopener noreferrer">{{$c.Label}}</a>{{end}}</p>{{end}}</li>{{end}}</ul>{{else}}<p>{{.FeedEmpty}}</p>{{end}}
{{else if eq .Kind "workshop"}}{{if .TypeName}}<p>{{.TypeName}}</p>{{end}}{{if .Canceled}}<p>This event has been canceled.</p>{{end}}<dl><dt>When</dt><dd><time datetime="{{.StartsAt}}">{{.DateLabel}}</time></dd><dt>Where</dt><dd>{{if .LocationLines}}{{range .LocationLines}}{{.}}<br>{{end}}{{else}}Location TBA{{end}}</dd></dl>{{if .SignupHref}}<p><a href="{{.SignupHref}}" target="_blank" rel="noopener noreferrer">Register for this event</a></p>{{end}}{{if .BodyHTML}}<div class="workshop-body">{{.BodyHTML}}</div>{{end}}<p><a href="/events">See all events</a></p>
{{else if eq .Kind "guidesIndex"}}<p>{{.GuidesLede}}</p><ul>{{range .GuideItems}}<li><a href="{{.Href}}">{{.Title}}</a><p>{{.Hook}}</p></li>{{end}}</ul><section><h2>{{.GuidesHeading}}</h2><p class="text-muted">{{.GuidesWorkshopLede}}</p><ul>{{range .WorkshopGuideItems}}<li><a href="{{.Href}}">{{.Title}}</a><p>{{.Hook}}</p></li>{{end}}</ul></section>
{{else if eq .Kind "guide"}}<p>{{.GuideHook}}</p><section><h2>{{.GuideEventsHeading}}</h2><p><a href="/events">{{.GuideEventsLink}}</a></p></section><section><h2>{{.GuideSignupHeading}}</h2><p>{{.GuideSignupLede}}</p><p><a href="/subscribe">{{.GuideSignupHeading}}</a></p></section><p><a href="/guides">{{.SeeAllGuidesLabel}}</a></p>
{{else if eq .Kind "archiveEntry"}}<p><time datetime="{{.DateAttr}}">{{.DateLabel}}</time></p>{{if .BodyHTML}}<div class="archive-body">{{.BodyHTML}}</div>{{end}}<p><a href="/archive">See the archive</a></p>
{{end}}</main>{{end}}`

// renderPage builds the HTML substituted into tokenBody for one resolved
// route (#0519's plan §4). pageNone -- every private, token-bearing,
// draft/withheld, or unknown route -- returns "", true: the served HTML
// keeps <div id="app"></div> byte-for-byte, exactly as it did before this
// issue.
//
// cacheable is false when a WorkshopSource/ArchiveSource error, or a
// mailing.RenderMarkdownPageHTML error, meant a list or body couldn't be
// built -- Render (seo.go) skips storing that degraded body so a transient
// store failure doesn't freeze a list-less page for the whole TTL. The
// <h1>, lede, and nav are still produced in that case (see the pageTemplate
// source above: the <h1> sits outside every per-kind branch).
func (r *Renderer) renderPage(p pageContent) (pageHTML string, cacheable bool) {
	switch p.kind {
	case pageNone:
		return "", true
	case pageStatic:
		// #0520: /about and /privacy render their full body from the shared
		// single source (staticpages.go's package-level staticPages, the
		// same JSON the SPA imports). The source file IS the route's source
		// (about.json -> "/about"), so a page present in the embedded
		// content directory is always servable here.
		if sp, ok := staticPages[p.path]; ok {
			return r.execTemplate(pageTemplateData{
				Kind: "content", H1: sp.H1,
				IntroBlocks: sp.Intro,
				Sections:    sp.Sections,
			}), true
		}
		copy := staticPageCopy[p.path]
		return r.execTemplate(pageTemplateData{
			Kind: "static", H1: copy.H1, Blocks: copy.Blocks,
		}), true
	case pageHome:
		// #0523: the home page's raw HTML carries the "Next up" list -- the
		// same selection and ordering the SPA renders (nextWorkshops caps
		// ListVisible-ordered upcoming workshops at NEXT_UP_LIMIT, so the
		// server mirrors buildWorkshopsIndexItems's ordering and slices at
		// nextUpLimit). Invalidation is shared: the "/" cache entry is
		// cleared by the same Site.Invalidate the workshop mutations call
		// (#0319, #0325). A source error renders the static copy without
		// the list and skips the cache, like pageWorkshopsIndex. #0748 adds
		// the "Latest from the feed" strip after it (selectHomeFeed); a posts
		// error leaves the strip out and skips the cache the same way.
		all, err := workshopsOrEmpty(r.workshop)
		upcoming, _ := buildWorkshopsIndexItems(all, r.now())
		if len(upcoming) > nextUpLimit {
			upcoming = upcoming[:nextUpLimit]
		}
		posts, perr := r.listPosts(homeFeedFetch)
		strip := buildFeedIndexItems(selectHomeFeed(posts, upcoming))
		copy := staticPageCopy["/"]
		return r.execTemplate(pageTemplateData{
			Kind: "home", H1: copy.H1, Blocks: copy.Blocks,
			NextUpHeading: homeNextUpH2, NextUpEmpty: homeNextUpEmpty, NextUpItems: upcoming,
			SeeAllLabel: homeSeeAll, ReadArchiveLabel: homeReadArchive,
			HomeFeedHeading: homeFeedH2, HomeFeedAllLabel: homeFeedAll, HomeFeedItems: strip,
		}), err == nil && perr == nil
	case pageWorkshopsIndex:
		all, err := workshopsOrEmpty(r.workshop)
		// #0519's plan §4: workshop filtering/order MUST mirror
		// internal/workshops/store.go's ListVisible -- see
		// buildWorkshopsIndexItems' own doc comment for the exact mirror.
		upcoming, past := buildWorkshopsIndexItems(all, r.now())
		return r.execTemplate(pageTemplateData{
			Kind: "workshopsIndex", H1: workshopsH1,
			UpcomingHeading: workshopsUpcomingH2, UpcomingEmpty: workshopsUpcomingEmpty, UpcomingItems: upcoming,
			PastHeading: workshopsPastH2, PastEmpty: workshopsPastEmpty, PastItems: past,
		}), err == nil
	case pageArchiveIndex:
		all, err := archiveOrEmpty(r.archive)
		items := buildArchiveIndexItems(all)
		return r.execTemplate(pageTemplateData{
			Kind: "archiveIndex", H1: archiveH1,
			ArchiveLede: archiveLede, ArchiveEmpty: archiveEmpty, ArchiveItems: items,
		}), err == nil
	case pageFeedIndex:
		items, err := r.listPosts(feedPageSize)
		return r.execTemplate(pageTemplateData{
			Kind: "feedIndex", H1: feedH1,
			FeedLede: feedLede, FeedEmpty: feedEmpty, FeedXMLLabel: feedXMLLabel,
			FeedItems: buildFeedIndexItems(items),
		}), err == nil
	case pageWorkshop:
		w := p.workshop
		bodyHTML, cacheable := renderMarkdownOrEmpty(w.BodyMD)
		return r.execTemplate(pageTemplateData{
			Kind: "workshop", H1: w.Title, TypeName: w.EventTypeName,
			Canceled:      w.Status == WorkshopCanceled,
			DateLabel:     workshopDateLabel(w.StartsAt, w.EndsAt),
			StartsAt:      w.StartsAt,
			LocationLines: workshopLocationLines(w.LocationName, w.LocationAddress),
			SignupHref:    safeSignupHref(w.SignUpURL),
			BodyHTML:      bodyHTML,
		}), cacheable
	case pageArchiveEntry:
		e := p.archive
		bodyHTML, cacheable := renderMarkdownOrEmpty(e.BodyMD)
		return r.execTemplate(pageTemplateData{
			Kind: "archiveEntry", H1: e.Subject,
			DateAttr: e.ArchivedAt, DateLabel: archiveDateLabel(e.ArchivedAt),
			BodyHTML: bodyHTML,
		}), cacheable
	case pageGuidesIndex:
		return r.execTemplate(pageTemplateData{
			Kind: "guidesIndex", H1: guidesH1, GuidesLede: guidesLede,
			GuideItems:    guideListItems(guides.Topics()),
			GuidesHeading: guidesWorkshopH2, GuidesWorkshopLede: guidesWorkshopLede,
			WorkshopGuideItems: guideListItems(guides.WorkshopGuides()),
		}), true
	case pageGuide:
		g, ok := guides.Lookup(p.guide)
		if !ok {
			return "", true
		}
		return r.execTemplate(pageTemplateData{
			Kind: "guide", H1: g.Title, GuideHook: g.Hook, SeeAllGuidesLabel: guidesSeeAll,
			GuideEventsHeading: guideEndEventsH2, GuideEventsLink: guideEndEventsLink,
			GuideSignupHeading: guideEndSignupH2, GuideSignupLede: guideEndSignupLede,
		}), true
	default:
		return "", true
	}
}

func guideListItems(gs []guides.Guide) []guideListItem {
	out := make([]guideListItem, 0, len(gs))
	for _, g := range gs {
		out = append(out, guideListItem{Href: g.Path(), Title: g.Title, Hook: g.Hook})
	}
	return out
}

// execTemplate renders data against pageTemplate's "body" template, always
// with fallbackNav -- every page kind (including pageNone's callers, which
// never reach here) gets the identical nav. A template execution error is a
// programmer error (a template referencing a field pageTemplateData doesn't
// have), never something a request can trigger, so this renders "" rather
// than panicking a live request.
func (r *Renderer) execTemplate(data pageTemplateData) string {
	data.Nav = fallbackNav
	var buf bytes.Buffer
	if err := pageTemplate.ExecuteTemplate(&buf, "body", data); err != nil {
		return ""
	}
	return buf.String()
}

// renderMarkdownOrEmpty renders md through mailing.RenderMarkdownPageHTML --
// the SAME call PublicArchiveHandler.GetBySlug (#0042) and
// internal/handlers/admin_workshop_preview.go's renderWorkshopBodyHTML make
// -- for a workshop or archive detail page's body (acceptance criterion 2:
// "the two must not diverge"). RenderMarkdownPageHTML (not
// RenderMarkdownHTML) is required here specifically: this body renders
// inside <main> below the page's own <h1> (the workshop title or archive
// subject), so a body Markdown heading must not itself become an <h1> --
// see RenderMarkdownPageHTML's own doc comment. An empty md renders to ""
// without calling the renderer, matching renderWorkshopBodyHTML's own
// "empty is not a crash" posture.
//
// The returned template.HTML is the ONLY template.HTML conversion anywhere
// in this file (#0519's plan §4). It is safe specifically because goldmark
// runs in safe mode here (no raw HTML, no <script>, no dangerous-scheme
// hrefs -- RenderMarkdownHTML's own doc comment, which RenderMarkdownPageHTML
// shares via the same campaignMarkdown instance) -- the exact same sanitized
// bytes the SPA already inserts unescaped via Svelte's {@html}. Running
// html/template's own escaping over it a second time would
// HTML-entity-encode the tags this fragment is made of, corrupting it
// rather than protecting anything.
func renderMarkdownOrEmpty(md string) (template.HTML, bool) {
	if md == "" {
		return "", true
	}
	rendered, err := mailing.RenderMarkdownPageHTML(md)
	if err != nil {
		return "", false
	}
	return template.HTML(rendered), true
}

// workshopsOrEmpty calls source.Workshops(), or returns an empty list with
// no error when source is nil (STORAGE=json, or before any workshop store
// is wired -- WorkshopSource's own doc comment).
func workshopsOrEmpty(source WorkshopSource) ([]Workshop, error) {
	if source == nil {
		return nil, nil
	}
	return source.Workshops()
}

// archiveOrEmpty mirrors workshopsOrEmpty for ArchiveSource.
func archiveOrEmpty(source ArchiveSource) ([]ArchiveEntry, error) {
	if source == nil {
		return nil, nil
	}
	return source.ArchiveEntries()
}

// buildWorkshopsIndexItems mirrors internal/workshops/store.go's
// ListVisible exactly (#0519's plan §3), over the WorkshopSource's full,
// unfiltered list rather than a second SQL query:
//
//   - Visible: Status is published or canceled, AND Published is true.
//   - Upcoming: StartsAt is empty (or unparseable -- treated as empty) OR
//     >= now, sorted by start ascending with empty/unparseable last.
//   - Past: StartsAt is non-empty and parseable AND < now, sorted by start
//     descending.
//   - Ties (including two empty StartsAt values) keep source order --
//     sort.SliceStable, matching ListVisible's own "ORDER BY starts_at ...,
//     id ASC/DESC" tie-break.
func buildWorkshopsIndexItems(all []Workshop, now time.Time) (upcoming, past []workshopListItem) {
	type dated struct {
		w        Workshop
		startsAt time.Time
		hasTime  bool
	}
	var visible []dated
	for _, w := range all {
		if (w.Status != WorkshopPublished && w.Status != WorkshopCanceled) || !w.Published {
			continue
		}
		d := dated{w: w}
		if w.StartsAt != "" {
			if t, err := time.Parse(time.RFC3339, w.StartsAt); err == nil {
				d.startsAt = t
				d.hasTime = true
			}
		}
		visible = append(visible, d)
	}

	var upcomingRaw, pastRaw []dated
	for _, d := range visible {
		if !d.hasTime || !d.startsAt.Before(now) {
			upcomingRaw = append(upcomingRaw, d)
		} else {
			pastRaw = append(pastRaw, d)
		}
	}
	sort.SliceStable(upcomingRaw, func(i, j int) bool {
		a, b := upcomingRaw[i], upcomingRaw[j]
		if !a.hasTime {
			return false // empty/unparseable always sorts last
		}
		if !b.hasTime {
			return true
		}
		return a.startsAt.Before(b.startsAt)
	})
	sort.SliceStable(pastRaw, func(i, j int) bool {
		return pastRaw[i].startsAt.After(pastRaw[j].startsAt)
	})

	for _, d := range upcomingRaw {
		upcoming = append(upcoming, toWorkshopListItem(d.w))
	}
	for _, d := range pastRaw {
		past = append(past, toWorkshopListItem(d.w))
	}
	return upcoming, past
}

// toWorkshopListItem builds one /events index row (#0519's plan §3):
// title link, a meta line combining the type name, date label and location label
// (prefixed "Canceled · " when the workshop's status is canceled), and the
// summary if non-empty.
func toWorkshopListItem(w Workshop) workshopListItem {
	meta := workshopDateLabel(w.StartsAt, w.EndsAt) + " · " + workshopLocationLabel(w.LocationName)
	if w.EventTypeName != "" {
		meta = w.EventTypeName + " · " + meta
	}
	if w.Status == WorkshopCanceled {
		meta = "Canceled · " + meta
	}
	return workshopListItem{Slug: w.Slug, Title: w.Title, Meta: meta, Summary: w.Summary}
}

// workshopLocationLabel mirrors web/src/lib/workshops.ts's
// workshopLocationLabel: the trimmed name, or "Location TBA".
func workshopLocationLabel(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Location TBA"
	}
	return name
}

// safeSignupHref is #0524's render gate for a workshop's external sign-up
// link, the server-side twin of web/src/lib/workshopDetail.ts's
// hasExternalSignup (#0054): the SAME validation the API applies at the
// admin boundary (#0152) -- internal/handlers.IsSafeLinkHref, the one Go
// implementation of that rule, applied to the RAW stored value. Its control
// character and scheme checks are the reason the raw value (not a
// pre-trimmed one) is what passes through it: a validator verdict on the
// stored bytes is what the boundary enforces, and this sweep
// (TestRender_WorkshopDetailSignupSweepsURLValidatorFixture) proves the
// fallback's render decision agrees with it case for case over the shared
// testdata/url_validators.json parity fixture. The RENDERED href is the
// trimmed value -- cosmetic only; IsSafeLinkHref has already accepted the
// raw form. An invalid or protocol-relative URL returns "" and the
// fallback renders no link at all -- the same "unsafe means absent"
// posture the SPA takes.
func safeSignupHref(signupURL string) string {
	if !handlers.IsSafeLinkHref(signupURL) {
		return ""
	}
	return strings.TrimSpace(signupURL)
}

// workshopLocationLines mirrors web/src/lib/workshopDetail.ts's
// workshopLocationLines for the fields seo.Workshop carries (location_note
// is not part of that struct -- see workshop.go's own doc comment; adding
// it is #0519's follow-up 1's kind of scope, not this slice's).
func workshopLocationLines(name, address string) []string {
	var lines []string
	if n := strings.TrimSpace(name); n != "" {
		lines = append(lines, n)
	}
	if a := strings.TrimSpace(address); a != "" {
		lines = append(lines, a)
	}
	return lines
}

// buildArchiveIndexItems filters all to Published entries, keeping source
// order (#0519's plan §3: the adapter's ArchiveEntries already returns
// ListArchived's archived_at DESC order; ArchiveSource's own doc comment
// says the same defence-in-depth filter sitemap.go's Build already applies
// -- this mirrors that, not a new rule).
func buildArchiveIndexItems(all []ArchiveEntry) []archiveListItem {
	var items []archiveListItem
	for _, e := range all {
		if !e.Published {
			continue
		}
		items = append(items, archiveListItem{
			Slug: e.Slug, Subject: e.Subject,
			DateAttr: e.ArchivedAt, DateLabel: archiveDateLabel(e.ArchivedAt),
			Preheader: e.Preheader,
		})
	}
	return items
}

// archiveDateLabel formats ArchiveEntry.ArchivedAt (a full RFC 3339 UTC
// timestamp -- cmd/opencircuit/campaign_archive_seo_source.go's
// toSEOArchiveEntry's own format) as "Jan 2, 2006" in America/Los_Angeles,
// mirroring web/src/lib/archive.ts's formatArchivedDate (#0519), which
// formats in the viewer's own browser timezone. Fixed to Pacific rather
// than a per-request timezone for the same reason workshopDateLabel below
// is -- there is no browser, and no per-request timezone, at HTML
// generation time. This is deliberately NOT ArchiveEntry.UpdatedAt (a bare
// UTC calendar date meant only for Sitemap's <lastmod>): parsing a bare
// date and reformatting it in another zone cannot recover the calendar day
// a Pacific viewer actually sees for a timestamp like 2026-09-13T01:18:11Z
// (evening of Sep 12 in San Francisco) -- only the full timestamp carries
// enough information to convert correctly. Empty or unparseable input
// returns "".
func archiveDateLabel(archivedAt string) string {
	if archivedAt == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, archivedAt)
	if err != nil {
		return ""
	}
	return t.In(losAngelesLocation()).Format("Jan 2, 2006")
}

// losAngelesLocation loads America/Los_Angeles once (time.LoadLocation is
// not free -- it parses a zoneinfo file, here via the time/tzdata blank
// import above rather than the host's own copy). A load failure is not
// expected -- time/tzdata bundles this zone -- but falls back to UTC rather
// than panicking a live request; workshopDateLabel's own zone-abbreviation
// suffix would then read "UTC" instead of "PDT"/"PST", a degraded label,
// not a crash.
var (
	workshopDateLocOnce sync.Once
	workshopDateLoc     *time.Location
)

func losAngelesLocation() *time.Location {
	workshopDateLocOnce.Do(func() {
		loc, err := time.LoadLocation("America/Los_Angeles")
		if err != nil {
			loc = time.UTC
		}
		workshopDateLoc = loc
	})
	return workshopDateLoc
}

// workshopDateLabel mirrors web/src/lib/workshops.ts's formatWorkshopDate,
// but fixed to America/Los_Angeles rather than the viewer's own browser
// timezone -- there is no browser, and no per-request timezone, at HTML
// generation time (#0519's plan §3). "" or an unparseable StartsAt returns
// "Date TBA". Otherwise: "Jan 2, 2006, 3:04 PM" in that zone; with a
// parseable EndsAt, "-3:04 PM" is appended (an en dash in real output --
// this comment stays ASCII per AGENTS.md §8's backslash-escape gotcha); the
// whole label always ends with a space and the zone abbreviation from that
// same instant's own "MST"-layout format (e.g. "PDT" in September), e.g.
// "Sep 12, 2026, 11:00 AM-12:30 PM PDT".
func workshopDateLabel(startsAt, endsAt string) string {
	if startsAt == "" {
		return "Date TBA"
	}
	start, err := time.Parse(time.RFC3339, startsAt)
	if err != nil {
		return "Date TBA"
	}
	loc := losAngelesLocation()
	startLocal := start.In(loc)
	label := startLocal.Format("Jan 2, 2006, 3:04 PM")
	if endsAt != "" {
		if end, err := time.Parse(time.RFC3339, endsAt); err == nil {
			label += "–" + end.In(loc).Format("3:04 PM")
		}
	}
	return label + " " + startLocal.Format("MST")
}

// listPosts reads the newest limit posts: the /feed fallback's first page
// (#0747) and the home strip's candidates (#0748). renderPage
// runs outside r.mu, so the source is read under the read lock. No source
// (STORAGE=json) is an empty page; a source error renders the empty state
// and is not cached, like pageArchiveIndex.
func (r *Renderer) listPosts(limit int) ([]feed.Item, error) {
	r.mu.RLock()
	src := r.posts
	r.mu.RUnlock()
	if src == nil {
		return nil, nil
	}
	return src.List(context.Background(), nil, limit, "")
}

// feedEventSlug is the event an event item is about: the slug in its
// link's /events/{slug} path, or "" (#0748). Mirrors homeFeed.ts's
// feedEventSlug.
func feedEventSlug(it feed.Item) string {
	if it.Kind != feed.KindEvent || it.Link == nil {
		return ""
	}
	u, err := url.Parse(it.Link.URL)
	if err != nil {
		return ""
	}
	slug, ok := strings.CutPrefix(strings.TrimSuffix(u.Path, "/"), "/events/")
	if !ok || slug == "" || strings.Contains(slug, "/") {
		return ""
	}
	return slug
}

// selectHomeFeed is the home strip's posts (#0748): newest first, skipping
// events already in Next up, at most homeFeedShow.
func selectHomeFeed(items []feed.Item, nextUp []workshopListItem) []feed.Item {
	skip := make(map[string]bool, len(nextUp))
	for _, w := range nextUp {
		skip[w.Slug] = true
	}
	var out []feed.Item
	for _, it := range items {
		if s := feedEventSlug(it); s != "" && skip[s] {
			continue
		}
		out = append(out, it)
		if len(out) == homeFeedShow {
			break
		}
	}
	return out
}

// buildFeedIndexItems turns feed items into the /feed fallback's rows
// (#0747): Pacific date labels, the direct link (never a short link, #0743)
// and only the channels with a public URL, as text links.
func buildFeedIndexItems(items []feed.Item) []feedListItem {
	out := make([]feedListItem, 0, len(items))
	for _, it := range items {
		row := feedListItem{
			ID:        it.ID,
			Kind:      string(it.Kind),
			DateAttr:  it.PostedAt.Format(time.RFC3339),
			DateLabel: it.PostedAt.In(losAngelesLocation()).Format("Mon, Jan 2, 2006, 3:04 PM"),
			Text:      it.Text,
		}
		if it.Link != nil && it.Link.URL != "" {
			row.LinkURL = it.Link.URL
			row.LinkTitle = it.Link.Title
			if strings.TrimSpace(row.LinkTitle) == "" {
				row.LinkTitle = it.Link.URL
			}
		}
		if it.Image != nil {
			row.ImageURL, row.ImageAlt = it.Image.URL, it.Image.Alt
		}
		for _, c := range it.Channels {
			if c.URL != nil {
				row.Channels = append(row.Channels, navLink{Href: *c.URL, Label: c.Label})
			}
		}
		out = append(out, row)
	}
	return out
}
