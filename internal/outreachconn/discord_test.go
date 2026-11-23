package outreachconn

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Discord connection (#0739). Every server is an httptest fake; nothing calls
// discord.com, and the token below is not a real one.
const discordTokenCanary = "fake-DISCORD-canary"

func TestNormalizeDiscordWebhookURL(t *testing.T) {
	got, err := Normalize(KeyDiscordWebhookURL, "  https://discord.com/api/webhooks/123/"+discordTokenCanary+"/ ")
	if err != nil || got != "https://discord.com/api/webhooks/123/"+discordTokenCanary {
		t.Fatalf("Normalize = %q, %v", got, err)
	}
	for _, bad := range []string{
		"https://example.com/api/webhooks/123/" + discordTokenCanary,
		"http://discord.com/api/webhooks/123/" + discordTokenCanary,
		discordTokenCanary,
		"https://discord.com/api/webhooks/123/" + discordTokenCanary + " x",
		"http://127.0.0.1:9/api/webhooks/1/" + discordTokenCanary,
	} {
		_, err := Normalize(KeyDiscordWebhookURL, bad)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Key != KeyDiscordWebhookURL {
			t.Errorf("Normalize(%.30q) = %v", bad, err)
			continue
		}
		if strings.Contains(err.Error(), discordTokenCanary) {
			t.Errorf("error quotes the value: %v", err)
		}
	}
}

func discordFake(t *testing.T, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != 200 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"message":"` + bodyCanary + `"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"1","name":"Open Circuit SF","channel_id":"2","guild_id":"3"}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Without WithLoopbackWebhooks a loopback webhook neither builds a client,
// saves, nor tests OK (#0740).
func TestManagerRefusesLoopbackWebhookWithoutOption(t *testing.T) {
	srv := discordFake(t, 200)
	url := srv.URL + "/api/webhooks/1/" + discordTokenCanary
	ctx := context.Background()
	m := NewManager(newFakeStore(nil), map[string]string{KeyDiscordWebhookURL: url}, quietLog())
	t.Cleanup(m.lookups.Wait)
	if err := m.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	if m.Discord() != nil {
		t.Error("a loopback webhook must not configure Discord without the option")
	}
	for _, g := range m.Snapshot().Groups {
		if g.Name == GroupDiscord && g.Error != errDiscord {
			t.Errorf("discord group = %+v, want error %q", g, errDiscord)
		}
	}
	_, err := m.Apply(ctx, map[string]string{KeyDiscordWebhookURL: url}, time.Now())
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Key != KeyDiscordWebhookURL {
		t.Errorf("Apply = %v, want a ValidationError for the webhook", err)
	} else if strings.Contains(err.Error(), discordTokenCanary) {
		t.Errorf("error quotes the value: %v", err)
	}
	if r := m.Test(ctx, GroupDiscord); r.OK {
		t.Errorf("Test = %+v, want not OK", r)
	}
}

func TestManagerDiscordGroupConfiguredWithoutValue(t *testing.T) {
	srv := discordFake(t, 200)
	url := srv.URL + "/api/webhooks/1/" + discordTokenCanary
	// Environment path.
	m := newMgr(t, newFakeStore(nil), map[string]string{KeyDiscordWebhookURL: url})
	if m.Discord() == nil {
		t.Fatal("env webhook must configure Discord")
	}
	var found bool
	for _, g := range m.Snapshot().Groups {
		if g.Name != GroupDiscord {
			continue
		}
		found = true
		if !g.Configured || len(g.Fields) != 1 || g.Fields[0].Value != "" || g.Fields[0].Source != SourceEnvironment {
			t.Errorf("group = %+v", g)
		}
	}
	if !found {
		t.Fatal("no discord group")
	}
	// Saved path.
	m2 := newMgr(t, newFakeStore(nil), nil)
	if m2.Discord() != nil {
		t.Fatal("unset must be nil")
	}
	var calls []Changed
	m2.OnChange(func(c Changed) { calls = append(calls, c) })
	if _, err := m2.Apply(context.Background(), map[string]string{KeyDiscordWebhookURL: url}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if m2.Discord() == nil || len(calls) != 1 || calls[0] != (Changed{Discord: true}) {
		t.Fatalf("after save: client %v calls %+v", m2.Discord(), calls)
	}
	if f := fieldOf(m2, KeyDiscordWebhookURL); f.Value != "" || f.Source != SourceDatabase {
		t.Errorf("field = %+v", f)
	}
	if m2.Account("discord") != "" {
		t.Error("discord has no account")
	}
}

func TestTestDiscordConnected(t *testing.T) {
	srv := discordFake(t, 200)
	m := testMgr(t, map[string]string{KeyDiscordWebhookURL: srv.URL + "/api/webhooks/1/" + discordTokenCanary})
	r := m.Test(context.Background(), GroupDiscord)
	if !r.OK || r.Detail != `Connected to the Discord webhook "Open Circuit SF"` {
		t.Fatalf("result = %+v", r)
	}
	if r := testMgr(t, nil).Test(context.Background(), GroupDiscord); r.OK || r.Error != "Not configured: paste the webhook URL first." {
		t.Fatalf("unset = %+v", r)
	}
}

func TestTestDiscordErrors(t *testing.T) {
	for status, want := range map[int]string{
		401: "Discord rejected the webhook token.",
		404: "Discord has no such webhook; it may have been deleted.",
		429: "Discord is rate limiting requests; try again shortly.",
		500: "Discord answered HTTP 500.",
	} {
		srv := discordFake(t, status)
		m := testMgr(t, map[string]string{KeyDiscordWebhookURL: srv.URL + "/api/webhooks/1/" + discordTokenCanary})
		r := m.Test(context.Background(), GroupDiscord)
		if r.OK || r.Error != want {
			t.Errorf("%d: %+v", status, r)
		}
		assertDiscordClean(t, r)
	}
	srv := discordFake(t, 200)
	u := srv.URL + "/api/webhooks/1/" + discordTokenCanary
	srv.Close()
	r := testMgr(t, map[string]string{KeyDiscordWebhookURL: u}).Test(context.Background(), GroupDiscord)
	if r.OK || r.Error != "Could not reach Discord." {
		t.Errorf("transport: %+v", r)
	}
	assertDiscordClean(t, r)
}

func assertDiscordClean(t *testing.T, r TestResult) {
	t.Helper()
	assertClean(t, r)
	if strings.Contains(r.Detail+r.Error, discordTokenCanary) {
		t.Errorf("result leaked the webhook token: %+v", r)
	}
}

func TestStoreSavesDiscordWebhookKey(t *testing.T) {
	pool := testPool(t)
	s := NewStore(pool)
	ctx := context.Background()
	v := "https://discord.com/api/webhooks/1/" + discordTokenCanary
	if err := s.Apply(ctx, map[string]string{KeyDiscordWebhookURL: v}, nil, time.Now()); err != nil {
		t.Fatalf("000060's CHECK must accept discord_webhook_url: %v", err)
	}
	if got, err := s.All(ctx); err != nil || got[KeyDiscordWebhookURL] != v {
		t.Fatalf("All = %v, %v", got, err)
	}
}
