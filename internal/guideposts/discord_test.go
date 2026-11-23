package guideposts

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/discord"
)

// Discord guide and standalone posts (#0739), against an httptest webhook;
// nothing calls discord.com. The token below is not a real one.
const fakeDiscordToken = "fake-discord-token"

type fakeDiscord struct {
	srv      *httptest.Server
	mu       sync.Mutex
	contents []string
}

func newFakeDiscord(t *testing.T) *fakeDiscord {
	t.Helper()
	f := &fakeDiscord{}
	base := "/api/webhooks/9/" + fakeDiscordToken
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == base:
			_, _ = w.Write([]byte(`{"id":"9","name":"OCSF","channel_id":"22","guild_id":"33"}`))
		case r.Method == http.MethodPost && r.URL.Path == base:
			var body struct {
				Content string `json:"content"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.contents = append(f.contents, body.Content)
			fmt.Fprintf(w, `{"id":"%d","channel_id":"22"}`, 700+len(f.contents))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func discordPub(t *testing.T, s *Store, f *fakeDiscord) *Publisher {
	t.Helper()
	dc, err := discord.New(f.srv.URL+"/api/webhooks/9/"+fakeDiscordToken, true)
	if err != nil {
		t.Fatal(err)
	}
	return NewPublisher(PublisherDeps{Store: s, Outbox: s.outbox, Settings: fakeSettings{}, Clients: clients{dc: dc}, PollInterval: time.Hour})
}

func TestPublisher_PostsDiscordGuidePost(t *testing.T) {
	s := newTestStore(t)
	f := newFakeDiscord(t)
	pub := discordPub(t, s, f)
	if !pub.ChannelConfigured("discord") || pub.ChannelConfigured("bluesky") {
		t.Fatal("ChannelConfigured wrong")
	}
	p := queued(t, s, "discord")
	runPass(t, pub)
	got, _ := s.Get(context.Background(), p.ID)
	if got.Status != "posted" || got.RemoteID == nil || *got.RemoteID != "701" || got.RemoteURL == nil || *got.RemoteURL != "https://discord.com/channels/33/22/701" {
		t.Fatalf("post = %+v", got)
	}
	if len(f.contents) != 1 || f.contents[0] != p.Body {
		t.Fatalf("contents = %q, body %q", f.contents, p.Body)
	}
	if p.DestinationURL == nil || !strings.Contains(*p.DestinationURL, "utm_source=discord") {
		t.Errorf("destination = %v", p.DestinationURL)
	}
}

func TestPublisher_PostsDiscordStandaloneUntracked(t *testing.T) {
	s := newTestStore(t)
	f := newFakeDiscord(t)
	pub := discordPub(t, s, f)
	p := standalone(t, s, "discord", "Thanks, everyone!", testLink, false, "")
	p, _, err := s.QueueNow(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	runPass(t, pub)
	got, _ := s.Get(context.Background(), p.ID)
	if got.Status != "posted" || got.RemoteID == nil || *got.RemoteID != "701" {
		t.Fatalf("post = %+v", got)
	}
	if len(f.contents) != 1 || f.contents[0] != "Thanks, everyone!\n\n"+testLink {
		t.Fatalf("contents = %q", f.contents)
	}
}

func TestStore_DiscordChannelAccepted(t *testing.T) {
	s := newTestStore(t)
	p := create(t, s, "baud-rate", "discord", "", "")
	if p.Channel != "discord" {
		t.Fatalf("channel = %q", p.Channel)
	}
	if _, err := s.pool.Exec(context.Background(), `UPDATE guide_posts SET channel = 'myspace' WHERE id = $1`, p.ID); err == nil {
		t.Fatal("guide_posts_channel_check accepted an unknown channel")
	}
}
