package outreach

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/discord"
)

// fakeDiscordToken is not a real token; every server here is an httptest
// fake and nothing calls discord.com (#0739).
const fakeDiscordToken = "fake-discord-token"

type fakeDiscord struct {
	srv *httptest.Server
	mu  sync.Mutex
	// status answers executes; 0 means 200 with a message.
	status, deleteStatus int
	posts                []map[string]any
	deleted              []string
}

func newFakeDiscord(t *testing.T) *fakeDiscord {
	t.Helper()
	f := &fakeDiscord{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		base := "/api/webhooks/9/" + fakeDiscordToken
		switch {
		case r.Method == http.MethodGet && r.URL.Path == base:
			_, _ = io.WriteString(w, `{"id":"9","name":"OCSF","channel_id":"22","guild_id":"33"}`)
		case r.Method == http.MethodPost && r.URL.Path == base && r.URL.Query().Get("wait") == "true":
			if f.status != 0 {
				w.WriteHeader(f.status)
				_, _ = io.WriteString(w, `{"message":"no"}`)
				return
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.posts = append(f.posts, body)
			fmt.Fprintf(w, `{"id":"%d","channel_id":"22"}`, 500+len(f.posts))
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, base+"/messages/"):
			f.deleted = append(f.deleted, strings.TrimPrefix(r.URL.Path, base+"/messages/"))
			if f.deleteStatus != 0 {
				w.WriteHeader(f.deleteStatus)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeDiscord) client(t *testing.T) *discord.Client {
	t.Helper()
	c, err := discord.New(f.srv.URL+"/api/webhooks/9/"+fakeDiscordToken, true)
	if err != nil || c == nil {
		t.Fatalf("discord.New: %v", err)
	}
	return c
}

func (f *fakeDiscord) postCount() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.posts) }

// seedDiscord seeds a prepared Discord post on o's (published) workshop.
func seedDiscord(t *testing.T, s *Store, o Outreach) Post {
	t.Helper()
	p, err := s.CreatePost(context.Background(), o.ID, "discord", "announce", "Join us {link}", "fp")
	if err != nil {
		t.Fatal(err)
	}
	p, _, err = s.SetPrepared(context.Background(), p.ID, fmt.Sprintf("d%d", p.ID), fmt.Sprintf("https://go.example.test/d%d", p.ID), "draft")
	if err != nil {
		t.Fatal(err)
	}
	id := p.ID
	t.Cleanup(func() {
		_, _ = s.pool.Exec(context.Background(), `DELETE FROM outbound_queue WHERE recipient = $1`, fmt.Sprintf("outreach_post:%d", id))
	})
	return p
}

func discordPublisher(t *testing.T, s *Store, dc *discord.Client, bsky *fakeBsky) *Publisher {
	t.Helper()
	p := newTestPublisher(t, s, bsky, nil, "")
	p.clients = staticClients{bs: p.clients.Bluesky(), dc: dc}
	return p
}

func TestDiscordChannel(t *testing.T) {
	ch, ok := ChannelByName("discord")
	if !ok || !ch.Automatic || ch.CharLimit != 2000 || ch.UTMSource != "discord" || ch.Label != "Discord" {
		t.Fatalf("discord channel = %+v, %v", ch, ok)
	}
	if got := strings.Join(AutomaticChannelNames(), ","); got != "bluesky,mastodon,discord" {
		t.Fatalf("AutomaticChannelNames = %s", got)
	}
}

func TestDraftDiscordCarriesLinkWithoutHashtags(t *testing.T) {
	ch, _ := ChannelByName("discord")
	for _, w := range Waves() {
		f := Facts{Title: "Solder Night", Summary: "Learn to solder.", Hashtags: "#sanfrancisco #electronics"}
		got := Draft(ch, w, f)
		if !strings.Contains(got, LinkToken) {
			t.Errorf("%s: no link token: %q", w.Name, got)
		}
		if strings.Contains(got, "#sanfrancisco") {
			t.Errorf("%s: carries hashtags: %q", w.Name, got)
		}
	}
}

func TestLengthDiscordCountsUTF16WithRealURLs(t *testing.T) {
	ch, _ := ChannelByName("discord")
	url := "https://go.example.test/" + strings.Repeat("a", 60)
	if got := Length(ch, "hi "+url); got != 3+len(url) {
		t.Fatalf("Length = %d", got)
	}
	if got := Length(ch, "😀"); got != 2 {
		t.Fatalf("astral = %d", got)
	}
	if err := ValidateForSend(ch, strings.Repeat("x", 2000)); err != nil {
		t.Fatalf("2000: %v", err)
	}
	if err := ValidateForSend(ch, strings.Repeat("x", 1999)+"😀"); err == nil || !strings.Contains(err.Error(), "2001") {
		t.Fatalf("2001: %v", err)
	}
}

func TestPublisher_PostsDiscordAndRecordsMessageID(t *testing.T) {
	s := NewStore(testPool(t))
	ctx := context.Background()
	fd := newFakeDiscord(t)
	pub := discordPublisher(t, s, fd.client(t), nil)
	o, _ := seedSendable(t, s)
	post := seedDiscord(t, s, o)
	if _, _, err := s.QueueNow(ctx, post.ID); err != nil {
		t.Fatal(err)
	}
	runPass(t, pub)
	got, _ := s.GetPost(ctx, post.ID)
	if got.Status != "posted" || got.RemoteID == nil || *got.RemoteID != "501" {
		t.Fatalf("post = %+v", got)
	}
	if got.RemoteURL == nil || *got.RemoteURL != "https://discord.com/channels/33/22/501" {
		t.Fatalf("remote_url = %v", got.RemoteURL)
	}
	if am, _ := json.Marshal(fd.posts[0]["allowed_mentions"]); string(am) != `{"parse":[]}` {
		t.Fatalf("allowed_mentions = %s", am)
	}
	if st, _, _ := queueState(t, s, post.ID); st != "sent" {
		t.Errorf("queue row = %q", st)
	}
}

func TestPublisher_DiscordUnconfiguredFailsOnlyItsOwnPost(t *testing.T) {
	s := NewStore(testPool(t))
	ctx := context.Background()
	bsky := newFakeBsky(t)
	pub := discordPublisher(t, s, nil, bsky)
	o, bpost := seedSendable(t, s)
	dpost := seedDiscord(t, s, o)
	for _, id := range []int64{bpost.ID, dpost.ID} {
		if _, _, err := s.QueueNow(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	runPass(t, pub)
	d, _ := s.GetPost(ctx, dpost.ID)
	if d.Status != "failed" || d.LastError == nil || !strings.Contains(*d.LastError, "Discord is not configured on this server") {
		t.Fatalf("discord post = %+v", d)
	}
	if b, _ := s.GetPost(ctx, bpost.ID); b.Status != "posted" {
		t.Fatalf("bluesky post = %+v", b)
	}
}

func TestPublisher_DiscordServerErrorRetries(t *testing.T) {
	s := NewStore(testPool(t))
	ctx := context.Background()
	fd := newFakeDiscord(t)
	fd.status = 503
	pub := discordPublisher(t, s, fd.client(t), nil)
	o, _ := seedSendable(t, s)
	post := seedDiscord(t, s, o)
	if _, _, err := s.QueueNow(ctx, post.ID); err != nil {
		t.Fatal(err)
	}
	runPass(t, pub)
	got, _ := s.GetPost(ctx, post.ID)
	if got.Status != "queued" || got.LastError == nil || strings.Contains(*got.LastError, fakeDiscordToken) {
		t.Fatalf("post = %+v", got)
	}
	if st, attempts, _ := queueState(t, s, post.ID); st != "queued" || attempts != 1 {
		t.Errorf("queue row %q attempts %d", st, attempts)
	}
}

func TestPublisher_DiscordRejectedIsPermanent(t *testing.T) {
	s := NewStore(testPool(t))
	ctx := context.Background()
	fd := newFakeDiscord(t)
	fd.status = 400
	pub := discordPublisher(t, s, fd.client(t), nil)
	o, _ := seedSendable(t, s)
	post := seedDiscord(t, s, o)
	if _, _, err := s.QueueNow(ctx, post.ID); err != nil {
		t.Fatal(err)
	}
	runPass(t, pub)
	got, _ := s.GetPost(ctx, post.ID)
	if got.Status != "failed" || got.LastError == nil || strings.Contains(*got.LastError, fakeDiscordToken) {
		t.Fatalf("post = %+v", got)
	}
	if st, attempts, _ := queueState(t, s, post.ID); st != "abandoned" || attempts != 1 {
		t.Errorf("queue row %q attempts %d", st, attempts)
	}
}

func TestDeleteRemote_DiscordDeletesMessage(t *testing.T) {
	fd := newFakeDiscord(t)
	pub := NewPublisher(PublisherDeps{Discord: fd.client(t), PollInterval: time.Hour})
	id := "501"
	if existed, err := pub.DeleteRemote(context.Background(), Post{Channel: "discord", RemoteID: &id}); !existed || err != nil {
		t.Fatalf("DeleteRemote = %v, %v", existed, err)
	}
	if len(fd.deleted) != 1 || fd.deleted[0] != "501" {
		t.Fatalf("deleted = %v", fd.deleted)
	}
	unconfigured := NewPublisher(PublisherDeps{PollInterval: time.Hour})
	if _, err := unconfigured.DeleteRemote(context.Background(), Post{Channel: "discord", RemoteID: &id}); err == nil || err.Error() != "Discord is not configured on this server" {
		t.Fatalf("unconfigured = %v", err)
	}
}

func TestDeleteRemote_DiscordAlreadyGoneIsSuccess(t *testing.T) {
	fd := newFakeDiscord(t)
	fd.deleteStatus = 404
	pub := NewPublisher(PublisherDeps{Discord: fd.client(t), PollInterval: time.Hour})
	id := "501"
	if existed, err := pub.DeleteRemote(context.Background(), Post{Channel: "discord", RemoteID: &id}); existed || err != nil {
		t.Fatalf("DeleteRemote = %v, %v", existed, err)
	}
}
