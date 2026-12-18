package outreach

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// PostImages (#0780): the shared image loader both publishers use.

func TestPostImagesNilIsSafe(t *testing.T) {
	var pi *PostImages
	p := "/media/x.png"
	if data, _, reason := pi.Load(&p); data != nil || reason != ThumbReasonNoStorage {
		t.Errorf("Load = %d bytes, %q", len(data), reason)
	}
	ids, notice, err := pi.MastodonMedia(context.Background(), nil, nil, nil)
	if ids != nil || notice != "" || err != nil {
		t.Errorf("MastodonMedia = %v, %q, %v", ids, notice, err)
	}
}

func TestPostImagesSharedAcrossPublishers(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "c.png"), []byte("\x89PNG\r\n\x1a\nfake"), 0o644); err != nil {
		t.Fatal(err)
	}
	pi := NewPostImages(func() string { return dir })
	pub := NewPublisher(PublisherDeps{Images: pi})
	cover := "/media/c.png"
	if !pub.ThumbOK(&cover) {
		t.Error("the publisher did not read the file through the shared PostImages")
	}
	if pub.images != pi {
		t.Error("the publisher built its own PostImages")
	}
}
