package seo

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/publicapi"
)

type llmsIn struct{}
type llmsOut struct{}

func llmsOps() []publicapi.Op {
	op := func(name, path, summary string) publicapi.Op {
		return publicapi.Define(api.Operation{Name: name, Method: http.MethodGet, Path: publicapi.Prefix + path, Summary: summary},
			func(context.Context, llmsIn) (llmsOut, error) { return llmsOut{}, nil }, func(llmsOut) string { return "" })
	}
	return []publicapi.Op{
		op("list_widgets", "widgets", "Widgets, newest first."),
		op("list_gadgets", "gadgets", "Gadgets, by name."),
	}
}

func TestBuildLLMsTxt_Shape(t *testing.T) {
	body := string(BuildLLMsTxt(testBaseURL, About(), llmsOps()))
	if !strings.HasPrefix(body, "# Open Circuit SF\n\n> ") {
		t.Fatalf("body does not start with H1 and blockquote:\n%.200s", body)
	}
	last := -1
	for _, h := range []string{"## Pages", "## Public MCP server", "## Public REST API", "## Feeds", "## Optional"} {
		i := strings.Index(body, "\n"+h+"\n")
		if i < 0 || i < last {
			t.Errorf("heading %q missing or out of order (at %d, previous %d)", h, i, last)
		}
		last = i
	}
	if !strings.HasSuffix(body, "\n") || strings.HasSuffix(body, "\n\n") {
		t.Errorf("body must end with exactly one newline")
	}
}

func TestBuildLLMsTxt_SummaryAndLinksFromAbout(t *testing.T) {
	a := About()
	if len(a.Intro) == 0 {
		t.Fatal("About().Intro is empty")
	}
	body := string(BuildLLMsTxt(testBaseURL, a, llmsOps()))
	if !strings.Contains(body, "\n> "+a.Intro[0]+"\n") {
		t.Errorf("blockquote is not About().Intro[0]")
	}
	email := strings.TrimPrefix(a.Links["email"], "mailto:")
	for _, want := range []string{a.Links["discord"], a.Links["luma"], email} {
		if want == "" || !strings.Contains(body, want) {
			t.Errorf("body missing About link %q", want)
		}
	}

	noDiscord := publicapi.AboutText{Intro: []string{"x"}, Links: map[string]string{"email": "mailto:a@example.com"}}
	if body := string(BuildLLMsTxt(testBaseURL, noDiscord, nil)); strings.Contains(body, "[Discord]") {
		t.Errorf("Discord line present without a discord link:\n%s", body)
	}
}

func TestBuildLLMsTxt_PagesFromFallbackNav(t *testing.T) {
	body := string(BuildLLMsTxt(testBaseURL, About(), llmsOps()))
	for _, n := range fallbackNav {
		if want := "[" + n.Label + "](" + testBaseURL + n.Href + ")"; !strings.Contains(body, want) {
			t.Errorf("body missing page %q", want)
		}
	}
}

func TestLLMsPageNotesKeysAreNavHrefs(t *testing.T) {
	hrefs := map[string]bool{}
	for _, n := range fallbackNav {
		hrefs[n.Href] = true
	}
	for k := range llmsPageNotes {
		if !hrefs[k] {
			t.Errorf("llmsPageNotes has %q, which is not a fallbackNav href", k)
		}
	}
}

func TestBuildLLMsTxt_NewToolAppearsWithoutEdit(t *testing.T) {
	body := string(BuildLLMsTxt(testBaseURL, About(), llmsOps()))
	for _, want := range []string{"`list_widgets`: Widgets, newest first.", "`GET /api/public/v1/widgets`"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestBuildLLMsTxt_NoAdminOrAdminAPIPaths(t *testing.T) {
	if strings.Contains(publicapi.Prefix, "/api/v1") {
		t.Fatalf("publicapi.Prefix %q contains /api/v1; the check below would be vacuous", publicapi.Prefix)
	}
	body := string(BuildLLMsTxt(testBaseURL, About(), llmsOps()))
	if !strings.Contains(body, publicapi.Prefix) {
		t.Errorf("body does not list the public API prefix")
	}
	for _, bad := range []string{"/admin", "/api/v1"} {
		if strings.Contains(body, bad) {
			t.Errorf("body contains %q", bad)
		}
	}
}

func TestLLMsTxtHandler_ServesPlainText(t *testing.T) {
	reg := publicapi.NewRegistry("test")
	reg.Add(llmsOps()...)
	rec := httptest.NewRecorder()
	LLMsTxtHandler(testBaseURL, reg).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, LLMsTxtPath, nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	got, _ := io.ReadAll(rec.Body)
	if want := BuildLLMsTxt(testBaseURL, About(), reg.Ops()); string(got) != string(want) {
		t.Errorf("handler body differs from BuildLLMsTxt")
	}
}
