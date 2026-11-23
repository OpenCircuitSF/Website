package discord

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// testToken is a fake token; no test calls discord.com.
const testToken = "fake-token_ABC123"

type fake struct {
	srv *httptest.Server
	mu  sync.Mutex
	// reqs records method, path, raw query and body of each request.
	reqs []recorded
	// respond decides the response to an execute (POST).
	execute func(w http.ResponseWriter, n int)
	info    func(w http.ResponseWriter)
	del     func(w http.ResponseWriter)
}

type recorded struct{ Method, Path, Query, Body string }

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{}
	f.execute = func(w http.ResponseWriter, n int) {
		_, _ = io.WriteString(w, `{"id":"111","channel_id":"222"}`)
	}
	f.info = func(w http.ResponseWriter) {
		_, _ = io.WriteString(w, `{"id":"1","name":"Open Circuit SF","channel_id":"222","guild_id":"333"}`)
	}
	f.del = func(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.reqs = append(f.reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		n := 0
		for _, q := range f.reqs {
			if q.Method == http.MethodPost {
				n++
			}
		}
		f.mu.Unlock()
		switch r.Method {
		case http.MethodPost:
			f.execute(w, n)
		case http.MethodGet:
			f.info(w)
		case http.MethodDelete:
			f.del(w)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) url() string { return f.srv.URL + "/discord/api/webhooks/42/" + testToken }

func (f *fake) client(t *testing.T) *Client {
	t.Helper()
	c, err := New(f.url(), true)
	if err != nil || c == nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestNewBlankIsNil(t *testing.T) {
	c, err := New("  ", false)
	if c != nil || err != nil {
		t.Fatalf("New blank = %v, %v", c, err)
	}
	if c.Enabled() {
		t.Fatal("nil client enabled")
	}
}

func TestParseWebhookURL(t *testing.T) {
	good := []string{
		"https://discord.com/api/webhooks/123/abc_DEF-9",
		"https://discordapp.com/api/webhooks/123/abc",
		"https://ptb.discord.com/api/webhooks/123/abc",
		"https://canary.discord.com/api/webhooks/123/abc/",
		"https://discord.com/api/v10/webhooks/123/abc",
	}
	for _, s := range good {
		if _, id, tok, err := ParseWebhookURL(s, false); err != nil || id == "" || tok == "" {
			t.Errorf("ParseWebhookURL(%q) = %q %q %v", s, id, tok, err)
		}
	}
	bad := []string{
		"http://discord.com/api/webhooks/123/secretabc",
		"https://example.com/api/webhooks/123/secretabc",
		"https://discord.com/api/webhooks/123/secretabc?x=1",
		"https://discord.com/api/webhooks/123/secretabc#frag",
		"https://user:pw@discord.com/api/webhooks/123/secretabc",
		"https://discord.com/api/webhooks/123",
		"https://discord.com/api/webhooks/12a/secretabc",
		"https://discord.com/evil/api/webhooks/123/secretabc",
		"not a url secretabc",
		"http://127.0.0.1:9999/discord/api/webhooks/1/secretabc",
		"http://localhost/x/webhooks/1/secretabc",
		"https://localhost/api/webhooks/1/secretabc",
		"http://[::1]:8080/api/webhooks/1/secretabc",
	}
	for _, s := range bad {
		_, _, _, err := ParseWebhookURL(s, false)
		if err == nil {
			t.Errorf("ParseWebhookURL(%q) accepted", s)
			continue
		}
		if strings.Contains(err.Error(), "secretabc") || strings.Contains(err.Error(), "discord.com/") {
			t.Errorf("error quotes input: %v", err)
		}
	}
}

// Loopback webhooks validate only when the caller allows them (#0740); the
// flag widens nothing else.
func TestParseWebhookURLLoopbackOnlyWhenAllowed(t *testing.T) {
	for _, c := range []struct{ url, tok string }{
		{"http://127.0.0.1:9999/discord/api/webhooks/1/demo-token", "demo-token"},
		{"http://localhost/x/webhooks/1/t", "t"},
	} {
		_, id, tok, err := ParseWebhookURL(c.url, true)
		if err != nil || id != "1" || tok != c.tok {
			t.Errorf("ParseWebhookURL(%q, true) = %q %q %v", c.url, id, tok, err)
		}
	}
	for _, s := range []string{
		"http://discord.com/api/webhooks/123/abc",
		"https://example.com/api/webhooks/123/abc",
	} {
		if _, _, _, err := ParseWebhookURL(s, true); err == nil {
			t.Errorf("ParseWebhookURL(%q, true) accepted", s)
		}
	}
	for _, s := range []string{
		"https://discord.com/api/webhooks/123/abc_DEF-9",
		"https://discordapp.com/api/webhooks/123/abc",
		"https://ptb.discord.com/api/webhooks/123/abc",
		"https://canary.discord.com/api/webhooks/123/abc/",
		"https://discord.com/api/v10/webhooks/123/abc",
	} {
		if _, _, _, err := ParseWebhookURL(s, true); err != nil {
			t.Errorf("ParseWebhookURL(%q, true) = %v", s, err)
		}
	}
}

func TestNewRefusesLoopbackByDefault(t *testing.T) {
	const u = "http://127.0.0.1:1/api/webhooks/1/t"
	if c, err := New(u, false); c != nil || err == nil {
		t.Errorf("New(loopback, false) = %v, %v; want nil client and an error", c, err)
	}
	if c, err := New(u, true); c == nil || err != nil {
		t.Errorf("New(loopback, true) = %v, %v; want a client", c, err)
	}
}

func TestExecuteSendsContentWithNoMentionsAndWait(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	m, err := c.Execute(context.Background(), "hello @everyone https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "111" || m.ChannelID != "222" || m.URL != "https://discord.com/channels/333/222/111" {
		t.Fatalf("message = %+v", m)
	}
	post := f.reqs[0]
	if post.Method != http.MethodPost || post.Path != "/discord/api/webhooks/42/"+testToken || post.Query != "wait=true" {
		t.Fatalf("request = %+v", post)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal([]byte(post.Body), &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 2 || string(body["allowed_mentions"]) != `{"parse":[]}` {
		t.Fatalf("body = %s", post.Body)
	}
	var content string
	_ = json.Unmarshal(body["content"], &content)
	if content != "hello @everyone https://example.com" {
		t.Fatalf("content = %q", content)
	}
}

func TestExecuteInfoFailureLeavesURLEmpty(t *testing.T) {
	f := newFake(t)
	f.info = func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) }
	m, err := f.client(t).Execute(context.Background(), "hi")
	if err != nil || m.ID != "111" || m.URL != "" {
		t.Fatalf("Execute = %+v, %v", m, err)
	}
}

func TestExecuteRateLimitShortRetriesOnce(t *testing.T) {
	f := newFake(t)
	f.execute = func(w http.ResponseWriter, n int) {
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"message":"You are being rate limited.","retry_after":0.25}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"5","channel_id":"222"}`)
	}
	c := f.client(t)
	var slept []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }
	m, err := c.Execute(context.Background(), "hi")
	if err != nil || m.ID != "5" {
		t.Fatalf("Execute = %+v, %v", m, err)
	}
	if len(slept) != 1 || slept[0] != 250*time.Millisecond {
		t.Fatalf("slept = %v", slept)
	}
}

func TestExecuteRateLimitLongIsTransient(t *testing.T) {
	f := newFake(t)
	f.execute = func(w http.ResponseWriter, n int) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"message":"slow down","retry_after":30}`)
	}
	c := f.client(t)
	c.sleep = func(context.Context, time.Duration) error { t.Fatal("slept"); return nil }
	_, err := c.Execute(context.Background(), "hi")
	var ae *APIError
	if !errors.As(err, &ae) || ae.RetryAfter != 30*time.Second || IsPermanent(err) || !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %#v", err)
	}
}

func TestExecuteClassifiesStatus(t *testing.T) {
	cases := []struct {
		status    int
		kind      error
		permanent bool
	}{
		{400, ErrInvalid, true}, {401, ErrAuth, true}, {403, ErrAuth, true},
		{404, ErrNotFound, true}, {413, ErrInvalid, true},
		{500, ErrServer, false}, {502, ErrServer, false}, {503, ErrServer, false},
	}
	for _, tc := range cases {
		f := newFake(t)
		f.execute = func(w http.ResponseWriter, n int) {
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, `{"message":"nope","code":50035}`)
		}
		_, err := f.client(t).Execute(context.Background(), "hi")
		if !errors.Is(err, tc.kind) || IsPermanent(err) != tc.permanent {
			t.Errorf("%d: err = %v permanent=%v", tc.status, err, IsPermanent(err))
		}
	}
}

func TestErrorsNeverContainWebhookToken(t *testing.T) {
	var errs []error
	for _, st := range []int{400, 401, 403, 404, 413, 429, 500} {
		f := newFake(t)
		st := st
		f.execute = func(w http.ResponseWriter, n int) {
			w.WriteHeader(st)
			// A hostile message echoing the token must still be redacted.
			_, _ = io.WriteString(w, `{"message":"bad `+testToken+`","retry_after":60}`)
		}
		f.del = f.execute2(st)
		f.info = func(w http.ResponseWriter) { w.WriteHeader(st) }
		c := f.client(t)
		_, err := c.Execute(context.Background(), "hi")
		errs = append(errs, err)
		_, err = c.DeleteMessage(context.Background(), "9")
		errs = append(errs, err)
		_, err = c.Info(context.Background())
		errs = append(errs, err)
	}
	// A closed server: a transport error.
	f := newFake(t)
	c := f.client(t)
	f.srv.Close()
	_, err := c.Execute(context.Background(), "hi")
	errs = append(errs, err)
	_, err = c.DeleteMessage(context.Background(), "9")
	errs = append(errs, err)
	// A context deadline.
	slow := newFake(t)
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	slow.execute = func(w http.ResponseWriter, n int) { <-block }
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = slow.client(t).Execute(ctx, "hi")
	errs = append(errs, err)

	for i, e := range errs {
		if e == nil {
			t.Fatalf("case %d: no error", i)
		}
		s := e.Error()
		if strings.Contains(s, testToken) || strings.Contains(s, "/webhooks/") {
			t.Errorf("case %d leaks the webhook: %s", i, s)
		}
	}
}

func (f *fake) execute2(st int) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		if st == http.StatusNotFound {
			st = http.StatusForbidden
		}
		w.WriteHeader(st)
		_, _ = io.WriteString(w, `{"message":"bad `+testToken+`"}`)
	}
}

func TestDeleteMessage(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	if ok, err := c.DeleteMessage(context.Background(), "77"); !ok || err != nil {
		t.Fatalf("204: %v %v", ok, err)
	}
	if got := f.reqs[0]; got.Method != http.MethodDelete || got.Path != "/discord/api/webhooks/42/"+testToken+"/messages/77" {
		t.Fatalf("request = %+v", got)
	}
	f.del = func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) }
	if ok, err := c.DeleteMessage(context.Background(), "77"); ok || err != nil {
		t.Fatalf("404: %v %v", ok, err)
	}
	f.del = func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) }
	if _, err := c.DeleteMessage(context.Background(), "77"); !errors.Is(err, ErrServer) {
		t.Fatalf("500: %v", err)
	}
	n := len(f.reqs)
	if _, err := c.DeleteMessage(context.Background(), "12/x"); err == nil || len(f.reqs) != n {
		t.Fatalf("malformed id: %v, requests %d -> %d", err, n, len(f.reqs))
	}
}

func TestLengthCountsUTF16(t *testing.T) {
	if got := Length("ab"); got != 2 {
		t.Fatalf("ascii = %d", got)
	}
	if got := Length("é😀"); got != 3 {
		t.Fatalf("astral = %d", got)
	}
	if got := Length("see https://example.com/a-long-path"); got != 35 {
		t.Fatalf("url = %d", got)
	}
}
