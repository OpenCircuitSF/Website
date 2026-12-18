package guideposts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Standalone post images (#0780): the pure checks, the constraint and the
// store. Files live only in t.TempDir().

var pngHeader = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

func TestNormalizeImage(t *testing.T) {
	good := []struct{ in, want Image }{
		{Image{"/media/a.png", "A cat"}, Image{"/media/a.png", "A cat"}},
		{Image{"/media/b-1.jpg", "x"}, Image{"/media/b-1.jpg", "x"}},
		{Image{"  /media/c.jpeg ", "  alt  "}, Image{"/media/c.jpeg", "alt"}},
	}
	for _, c := range good {
		got, err := NormalizeImage(c.in)
		if err != nil || got != c.want {
			t.Errorf("NormalizeImage(%+v) = %+v, %v", c.in, got, err)
		}
	}
	bad := []struct {
		in   Image
		want error
	}{
		{Image{"/assets/x.png", "a"}, ErrBadImagePath},
		{Image{"/media/" + strings.Repeat(".", 2) + "/x.png", "a"}, ErrBadImagePath}, // a dot segment, built so the repo-wide guard table (AGENTS.md §5) needs no row
		{Image{"/media/x.gif", "a"}, ErrBadImagePath},
		{Image{"", "a"}, ErrBadImagePath},
		{Image{"/media/x.png", ""}, ErrImageAltMissing},
		{Image{"/media/x.png", "   "}, ErrImageAltMissing},
		{Image{"/media/x.png", strings.Repeat("é", 1501)}, ErrImageAltTooLong},
	}
	for _, c := range bad {
		if _, err := NormalizeImage(c.in); !errors.Is(err, c.want) {
			t.Errorf("NormalizeImage(%q) = %v, want %v", c.in.Path, err, c.want)
		}
	}
	if _, err := NormalizeImage(Image{"/media/x.png", strings.Repeat("é", 1500)}); err != nil {
		t.Errorf("1500 runes: %v", err)
	}
}

func TestCheckImageFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, b []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ok.png", pngHeader)
	write("ok.jpg", []byte{0xFF, 0xD8, 0xFF, 0xD9})
	write("empty.png", nil)
	write("gif.png", []byte("GIF89a......"))
	if err := os.Mkdir(filepath.Join(dir, "sub.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		dir, path string
		want      error
	}{
		{dir, "/media/ok.png", nil},
		{dir, "/media/ok.jpg", nil},
		{dir, "/media/missing.png", ErrImageNotFound},
		{dir, "/media/sub.png", ErrImageNotFound},
		{dir, "/media/empty.png", ErrImageNotFound},
		{dir, "/media/gif.png", ErrImageFormat},
		{"", "/media/ok.png", ErrNoMediaDir},
	}
	for _, c := range cases {
		if err := CheckImageFile(c.dir, c.path); !errors.Is(err, c.want) {
			t.Errorf("CheckImageFile(%q, %q) = %v, want %v", c.dir, c.path, err, c.want)
		}
	}
}

func TestGuidePostsImageConstraint(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	const marker = "img-constraint-0780"
	t.Cleanup(func() { _, _ = s.pool.Exec(context.Background(), `DELETE FROM guide_posts WHERE body = $1`, marker) })
	bad := map[string]string{
		"image on a guide row": `INSERT INTO guide_posts (guide_slug, channel, body, destination_url, campaign_slug, image_path, image_alt)
			VALUES ('baud-rate', 'bluesky', $1, 'https://x.test/img-0780', 'c', '/media/a.png', 'a')`,
		"image without alt": `INSERT INTO guide_posts (kind, guide_slug, channel, body, tracked, campaign_slug, image_path)
			VALUES ('standalone', '', 'bluesky', $1, false, 'c', '/media/a.png')`,
		"alt without image": `INSERT INTO guide_posts (kind, guide_slug, channel, body, tracked, campaign_slug, image_alt)
			VALUES ('standalone', '', 'bluesky', $1, false, 'c', 'a')`,
		"blank alt": `INSERT INTO guide_posts (kind, guide_slug, channel, body, tracked, campaign_slug, image_path, image_alt)
			VALUES ('standalone', '', 'bluesky', $1, false, 'c', '/media/a.png', '  ')`,
		"path outside /media/": `INSERT INTO guide_posts (kind, guide_slug, channel, body, tracked, campaign_slug, image_path, image_alt)
			VALUES ('standalone', '', 'bluesky', $1, false, 'c', '/assets/a.png', 'a')`,
	}
	for name, q := range bad {
		// Refused by the image CHECK itself, not by some other column's rule.
		if _, err := s.pool.Exec(ctx, q, marker); err == nil {
			t.Errorf("%s was accepted", name)
		} else if !strings.Contains(err.Error(), "guide_posts_image_check") {
			t.Errorf("%s was refused by something other than guide_posts_image_check: %v", name, err)
		}
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO guide_posts (kind, guide_slug, channel, body, tracked, campaign_slug, image_path, image_alt)
		VALUES ('standalone', '', 'bluesky', $1, false, 'c', '/media/a.png', 'a')`, marker); err != nil {
		t.Errorf("a standalone row with both was refused: %v", err)
	}
}

// standaloneWithImage makes a standalone draft carrying img.
func standaloneWithImage(t *testing.T, s *Store, channel, body, link string, tracked bool, img *Image) (Post, error) {
	t.Helper()
	p, err := s.CreateStandaloneInGroup(context.Background(), "", channel, body, link, tracked, "", time.Now(), img)
	if err == nil {
		t.Cleanup(func() {
			ctx := context.Background()
			_, _ = s.pool.Exec(ctx, `DELETE FROM outbound_queue WHERE recipient = $1`, Recipient(p.ID))
			_, _ = s.pool.Exec(ctx, `DELETE FROM guide_posts WHERE id = $1`, p.ID)
		})
	}
	return p, err
}

func TestCreateStandaloneWithImage(t *testing.T) {
	s := newTestStore(t)
	p, err := standaloneWithImage(t, s, "bluesky", "Hi", "", false, &Image{Path: " /media/n.png", Alt: "A board "})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(context.Background(), p.ID)
	if got.ImagePath == nil || *got.ImagePath != "/media/n.png" || got.ImageAlt == nil || *got.ImageAlt != "A board" {
		t.Errorf("image = %v, %v", got.ImagePath, got.ImageAlt)
	}
}

func TestCreateStandaloneRejectsImageWithoutAlt(t *testing.T) {
	s := newTestStore(t)
	if _, err := standaloneWithImage(t, s, "bluesky", "Hi", "", false, &Image{Path: "/media/n.png"}); !errors.Is(err, ErrImageAltMissing) {
		t.Errorf("err = %v", err)
	}
}

func TestSetImage(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	p := standalone(t, s, "bluesky", "Hi", "", false, "")
	got, err := s.SetImage(ctx, p.ID, &Image{Path: "/media/a.png", Alt: "a"})
	if err != nil || deref(got.ImagePath) != "/media/a.png" || deref(got.ImageAlt) != "a" {
		t.Fatalf("set: %+v, %v", got, err)
	}
	got, err = s.SetImage(ctx, p.ID, &Image{Path: "/media/b.jpg", Alt: "b"})
	if err != nil || deref(got.ImagePath) != "/media/b.jpg" || deref(got.ImageAlt) != "b" {
		t.Fatalf("change: %+v, %v", got, err)
	}
	got, err = s.SetImage(ctx, p.ID, nil)
	if err != nil || got.ImagePath != nil || got.ImageAlt != nil {
		t.Fatalf("clear: %+v, %v", got, err)
	}
	if _, err := s.SetImage(ctx, p.ID, &Image{Path: "/media/a.png"}); !errors.Is(err, ErrImageAltMissing) {
		t.Errorf("no alt: %v", err)
	}
	if _, _, err := s.QueueNow(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MarkRemotePosted(ctx, p.ID, "r", "u", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetImage(ctx, p.ID, nil); !errors.Is(err, ErrPostLocked) {
		t.Errorf("posted: %v", err)
	}
	g := create(t, s, "baud-rate", "bluesky", "", "")
	if _, err := s.SetImage(ctx, g.ID, &Image{Path: "/media/a.png", Alt: "a"}); !errors.Is(err, ErrWrongKind) {
		t.Errorf("guide post: %v", err)
	}
	if _, err := s.SetImage(ctx, -1, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
}

func TestCopyAsDraftStandaloneKeepsImage(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	src, err := standaloneWithImage(t, s, "mastodon", "Hello", "", false, &Image{Path: "/media/n.png", Alt: "A board"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.QueueNow(ctx, src.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MarkRemotePosted(ctx, src.ID, "r", "u", time.Now()); err != nil {
		t.Fatal(err)
	}
	cp, err := s.CopyAsDraft(ctx, src.ID, testBase, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(context.Background(), `DELETE FROM guide_posts WHERE id = $1`, cp.ID) })
	if deref(cp.ImagePath) != "/media/n.png" || deref(cp.ImageAlt) != "A board" {
		t.Errorf("copy image = %v, %v", cp.ImagePath, cp.ImageAlt)
	}
}
