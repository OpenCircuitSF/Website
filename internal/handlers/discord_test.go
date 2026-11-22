package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brennanMKE/OpenCircuitSF/internal/audit"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreachconn"
)

// Discord as a third channel (#0739). Every server is an httptest fake;
// nothing calls discord.com. The token is a canary, not a real one.
const discordWebhookCanary = "fake-DISCORD-WEBHOOK-CANARY"

func TestListChannelsV1IncludesDiscord(t *testing.T) {
	e := newV1GuidePostsEnv(t, fakePosting{"discord": true})
	rec := e.call(t, http.MethodGet, "/api/v1/channels", e.read, "")
	got := v1Decode[channelsV1](t, rec)
	if len(got.Channels) != 3 {
		t.Fatalf("channels = %+v", got.Channels)
	}
	d := got.Channels[2]
	if d.Name != "discord" || d.Label != "Discord" || d.CharLimit != 2000 || !d.Configured || d.URLWeight != 0 || d.ByteLimit != 0 ||
		d.Counting != "UTF-16 code units; each URL counts at its real length" {
		t.Errorf("discord = %+v", d)
	}
}

func TestCreateGuidePostsV1DiscordNotConnected(t *testing.T) {
	e := newV1GuidePostsEnv(t, bothConnected())
	body := fmt.Sprintf(`{"slug":%q,"channels":["bluesky","discord"]}`, e.slug)
	d := e.wantFieldError(t, e.call(t, http.MethodPost, "/api/v1/guide-posts", e.write, body), "channels.discord")
	if d.Fields["channels.discord"] != "Discord is not connected" {
		t.Errorf("message %q", d.Fields["channels.discord"])
	}
	if n := e.postCount(t); n != 0 {
		t.Errorf("%d rows created", n)
	}
}

func TestCreateStandalonePostsV1Discord(t *testing.T) {
	e := newV1GuidePostsEnv(t, fakePosting{"bluesky": true, "mastodon": true, "discord": true})
	out := e.createStandaloneV1(t, `{"channels":["bluesky","mastodon","discord"],"body":"News {link}","link":"`+spLink+`"}`)
	if len(out.Results) != 3 || out.Results[2].Channel != "discord" {
		t.Fatalf("results %+v", out.Results)
	}
	p := out.Results[2].Post
	if p == nil || p.Channel != "discord" || p.ShortURL == nil || !strings.Contains(p.Body, *p.ShortURL) || p.DestinationURL == nil ||
		!strings.Contains(*p.DestinationURL, "utm_source=discord") {
		t.Errorf("discord post %+v", out.Results[2])
	}
}

func TestOutreachConnections_DiscordSecretNeverReturnedOrAudited(t *testing.T) {
	e := newConnEnv(t, nil)
	hook := "https://discord.com/api/webhooks/123/" + discordWebhookCanary
	code, body := e.admin(t, "PATCH", "/admin/outreach-connections", `{"values":{"discord_webhook_url":"`+hook+`"}}`)
	if code != 200 {
		t.Fatalf("patch %d %s", code, body)
	}
	if strings.Contains(string(body), discordWebhookCanary) || strings.Contains(string(body), "/webhooks/") {
		t.Errorf("PATCH response leaks the webhook: %s", body)
	}
	if f := connField(t, body, "discord_webhook_url"); f["source"] != "database" || f["value"] != nil {
		t.Errorf("field = %v", f)
	}
	_, got := e.admin(t, "GET", "/admin/outreach-connections", "")
	if strings.Contains(string(got), discordWebhookCanary) || strings.Contains(string(got), "/webhooks/") {
		t.Errorf("GET leaks the webhook: %s", got)
	}
	rows := e.auditRows(t)
	if len(rows) != 1 || !strings.Contains(rows[0], "discord_webhook_url") || strings.Contains(rows[0], discordWebhookCanary) || strings.Contains(rows[0], "/webhooks/") {
		t.Errorf("audit rows = %v", rows)
	}
	if e.mgr.Discord() == nil {
		t.Error("saved webhook must configure Discord")
	}
	// A rejected value is named by key, never echoed.
	code, body = e.admin(t, "PATCH", "/admin/outreach-connections", `{"values":{"discord_webhook_url":"https://evil.example/api/webhooks/1/`+discordWebhookCanary+`"}}`)
	if code != 400 || !strings.Contains(string(body), "discord_webhook_url") || strings.Contains(string(body), discordWebhookCanary) {
		t.Errorf("bad value: %d %s", code, body)
	}
}

func TestOutreachConnections_TestDiscordRoute(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/webhooks/5/"+discordWebhookCanary {
			_, _ = io.WriteString(w, `{"id":"5","name":"Open Circuit SF","channel_id":"1","guild_id":"2"}`)
			return
		}
		w.WriteHeader(404)
	}))
	defer fake.Close()
	e := newConnEnv(t, nil)
	if code, body := e.admin(t, "PATCH", "/admin/outreach-connections",
		`{"values":{"discord_webhook_url":"`+fake.URL+`/api/webhooks/5/`+discordWebhookCanary+`"}}`); code != 200 {
		t.Fatalf("save: %d %s", code, body)
	}
	code, body := e.admin(t, "POST", "/admin/outreach-connections/discord/test", "")
	var res struct {
		OK     bool   `json:"ok"`
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(body, &res)
	if code != 200 || !res.OK || res.Detail != `Connected to the Discord webhook "Open Circuit SF"` || strings.Contains(string(body), discordWebhookCanary) {
		t.Errorf("discord test: %d %s", code, body)
	}
}

func TestOutreachConnectionsStatusV1ListsDiscordWithoutValue(t *testing.T) {
	e := newV1OutreachEnv(t)
	ctx := context.Background()
	e.pool.Exec(ctx, `DELETE FROM outreach_connection_values`)
	t.Cleanup(func() { e.pool.Exec(context.Background(), `DELETE FROM outreach_connection_values`) })
	mgr := outreachconn.NewManager(outreachconn.NewStore(e.pool), map[string]string{
		outreachconn.KeyDiscordWebhookURL: "https://discord.com/api/webhooks/7/" + discordWebhookCanary,
	}, connQuiet())
	if err := mgr.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	e.h.SetConnections(NewAdminOutreachConnectionsHandler(mgr, audit.New(e.pool)))
	body := e.call(t, "/api/v1/outreach/connections", e.read)
	if strings.Contains(string(body), discordWebhookCanary) || strings.Contains(string(body), "/webhooks/") {
		t.Fatalf("response carries the webhook: %s", body)
	}
	var got outreachConnectionsV1
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	var set bool
	for _, g := range got.Groups {
		for _, f := range g.Fields {
			if f.Key == outreachconn.KeyDiscordWebhookURL {
				set = f.Set && f.Source == string(outreachconn.SourceEnvironment)
			}
		}
	}
	if !set {
		t.Errorf("discord field missing or unset: %s", body)
	}
	var groupConfigured bool
	for _, g := range got.Groups {
		if g.Name == outreachconn.GroupDiscord {
			groupConfigured = g.Configured
		}
	}
	var listed bool
	for _, c := range got.Channels {
		listed = listed || c.Name == "discord" && c.Automatic
	}
	if !groupConfigured || !listed {
		t.Errorf("discord group configured %v, channel listed %v: %s", groupConfigured, listed, body)
	}
}

func TestTakedown_DiscordPost(t *testing.T) {
	fp := &fakeTakedownPosting{fakePosting: fakePosting{"discord": true}, existed: true}
	e := newOutreachEnvPosting(t, true, fp)
	_, id, _, _ := seedPostedBluesky(t, e, "discord")
	if _, err := e.pool.Exec(context.Background(),
		`UPDATE outreach_posts SET remote_id = '501', remote_url = 'https://discord.com/channels/3/2/501' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	code, b := e.do(t, http.MethodPost, fmt.Sprintf("/admin/outreach-posts/%d/takedown", id), "")
	if code != http.StatusOK {
		t.Fatalf("takedown = %d %s", code, b)
	}
	if got := decodeOutreach[takedownView](t, b); got.Status != "draft" {
		t.Errorf("view = %+v", got)
	}
	if len(fp.calls) != 1 || fp.calls[0].Channel != "discord" || fp.calls[0].RemoteID == nil || *fp.calls[0].RemoteID != "501" {
		t.Errorf("calls = %+v", fp.calls)
	}
}
