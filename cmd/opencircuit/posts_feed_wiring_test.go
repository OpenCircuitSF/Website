package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/auth"
	"github.com/brennanMKE/OpenCircuitSF/internal/config"
	"github.com/brennanMKE/OpenCircuitSF/internal/feed"
	"github.com/brennanMKE/OpenCircuitSF/internal/middleware"
)

// fakePostsWiringSource serves one sent post for the #0749 wiring test.
type fakePostsWiringSource struct{}

func (fakePostsWiringSource) List(context.Context, *feed.Cursor, int, feed.Kind) ([]feed.Item, error) {
	u := "https://bsky.app/profile/x/post/wiring"
	return []feed.Item{{
		ID: "wiring-item-1", Kind: feed.KindNote, PostedAt: time.Now(), Text: "Wiring post",
		Channels: []feed.Channel{{Name: "bluesky", Label: "Bluesky", URL: &u}},
	}}, nil
}

// TestMountAndServe_PostsFeedRoute is #0749: the real mountAndServe registers
// GET /feed.xml on the shared Site. Setup mirrors events_ics_wiring_test.go.
func TestMountAndServe_PostsFeedRoute(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("close probe listener: %v", err)
	}

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	cfg := &config.Config{
		Port:             port,
		BaseURL:          baseURL,
		WebAuthnRPID:     "localhost",
		WebAuthnRPOrigin: baseURL,
	}

	site, err := buildSEOSite(cfg, nil, nil)
	if err != nil {
		t.Fatalf("build seo site: %v", err)
	}
	site.SetPostsFeed(fakePostsWiringSource{})

	requireSession := middleware.RequireSession(auth.NewStore(nil))
	requireAdmin := func(next http.Handler) http.Handler {
		return requireSession(middleware.RequireAdmin(next))
	}

	errCh := make(chan error, 1)
	ready := make(chan struct{})
	go func() {
		errCh <- mountAndServe(cfg, okPinger{},
			nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
			nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
			nil, nil, nil, nil, nil, nil,
			nil, site, requireSession, requireAdmin, nil, ready)
	}()
	client := newShutdownWiringClient()
	waitForHealthy(t, client, baseURL, errCh, ready)

	resp, err := client.Get(baseURL + "/feed.xml")
	if err != nil {
		t.Fatalf("GET /feed.xml: %v", err)
	}
	b, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/atom+xml") {
		t.Errorf("Content-Type = %q", got)
	}
	body := string(b)
	if !strings.Contains(body, `<feed xmlns="http://www.w3.org/2005/Atom"`) || !strings.Contains(body, "/feed#wiring-item-1") {
		t.Errorf("body missing Atom root or entry id:\n%s", body)
	}

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("mountAndServe returned %v after SIGTERM, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("mountAndServe did not return within 10s of SIGTERM")
	}
	signal.Reset(syscall.SIGTERM)
}
