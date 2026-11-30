package seo

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/brennanMKE/OpenCircuitSF/internal/publicapi"
	"github.com/brennanMKE/OpenCircuitSF/internal/publicmcp"
)

// LLMsTxtPath is where the llms.txt file is served (#0757).
const LLMsTxtPath = "/llms.txt"

// llmsPageNotes is an optional note per fallbackNav href. A page missing
// here is listed by its label alone.
var llmsPageNotes = map[string]string{
	"/":          "home page and the next events",
	"/events":    "upcoming and past workshops",
	"/guides":    "how-to guides that go with the workshops",
	"/feed":      "posts to Bluesky, Mastodon and other channels",
	"/about":     "what the group is and how to join",
	"/subscribe": "join the mailing list",
	"/archive":   "past newsletter issues",
	"/docs":      "how to use the site, including with AI agents",
	"/privacy":   "privacy policy",
}

// BuildLLMsTxt renders llms.txt in the llmstxt.org shape (#0757): an H1, a
// blockquote summary, then link sections. Every part comes from a live
// source: SiteName and the About copy's first intro paragraph, fallbackNav
// for the pages, ops (the public registry) for the tools and REST paths,
// and the About links get_about also reads for the Optional section.
func BuildLLMsTxt(baseURL string, about publicapi.AboutText, ops []publicapi.Op) []byte {
	base := strings.TrimRight(baseURL, "/")
	var b strings.Builder
	line := func(parts ...string) {
		for _, p := range parts {
			b.WriteString(p)
		}
		b.WriteString("\n")
	}

	line("# ", SiteName)
	line()
	if len(about.Intro) > 0 {
		line("> ", about.Intro[0])
		line()
	}

	line("## Pages")
	line()
	for _, n := range fallbackNav {
		if note, ok := llmsPageNotes[n.Href]; ok {
			line("- [", n.Label, "](", base, n.Href, "): ", note)
		} else {
			line("- [", n.Label, "](", base, n.Href, ")")
		}
	}
	line()

	line("## Public MCP server")
	line()
	line("- [MCP endpoint](", base, publicmcp.Path, "): Streamable HTTP, read-only, no account or key. Connect with `claude mcp add --transport http opencircuitsf ", base, publicmcp.Path, "`")
	line("- [How to use it](", base, publicmcp.DocsPath, "): setup for Claude Code and other clients")
	line("- [Server Card](", base, publicmcp.CardPath, "): connection details (SEP-2127)")
	line("- [AI Catalog](", base, publicmcp.CatalogPath, "): points at the Server Card")
	line()
	line("Tools, limited to ", strconv.Itoa(publicapi.RequestsPerMinute), " requests a minute per IP, shared with the REST API:")
	line()
	for _, op := range ops {
		line("- `", op.Name, "`: ", op.Summary)
	}
	line()

	line("## Public REST API")
	line()
	line("The same operations as JSON over GET, no key, CORS open.")
	line()
	line("- [OpenAPI document](", base, publicapi.OpenAPIPath, ")")
	for _, op := range ops {
		line("- `GET ", op.Path, "`: `", op.Name, "`")
	}
	line()

	line("## Feeds")
	line()
	line("- [Upcoming events (iCalendar)](", base, "/events.ics)")
	line("- [Posts (Atom)](", base, "/feed.xml)")
	line("- [Newsletter (Atom)](", base, "/archive/feed.xml)")
	line("- [Sitemap](", base, "/sitemap.xml)")
	line()

	line("## Optional")
	line()
	if email := strings.TrimPrefix(about.Links["email"], "mailto:"); email != "" {
		line("- [Contact](mailto:", email, "): ", email)
	}
	if d := about.Links["discord"]; d != "" {
		line("- [Discord](", d, ")")
	}
	if c := about.Links["luma"]; c != "" {
		line("- [Calendar](", c, ")")
	}

	return []byte(b.String())
}

// LLMsTxtHandler serves BuildLLMsTxt for the public registry (#0757).
//
// The body is Markdown but is served as text/plain: llmstxt.org names no
// media type, every agent reads text/plain, and browsers tend to download
// text/markdown instead of showing it. robots.txt is served the same way.
//
// It is built once, here: the registry is complete when it is passed in and
// About reads embedded JSON, so nothing changes while the process runs.
//
// It lists public surfaces only. The admin MCP server and the admin REST
// API need an admin key and robots.txt disallows them, so they never
// appear.
func LLMsTxtHandler(baseURL string, reg *publicapi.Registry) http.Handler {
	body := BuildLLMsTxt(baseURL, About(), reg.Ops())
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(body)
	})
}
