package outreach

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/brennanMKE/OpenCircuitSF/internal/bluesky"
	"github.com/brennanMKE/OpenCircuitSF/internal/mastodon"
	"github.com/brennanMKE/OpenCircuitSF/internal/media"
)

// PostImages loads uploaded /media/ images for social posts. The Outreach
// and guide-post publishers share one (#0780), so both use one shrink cache.
// A nil *PostImages is safe and loads nothing.
type PostImages struct {
	dir    func() string
	thumbs thumbCache
}

// NewPostImages builds a PostImages reading the media directory from dir on
// every load. A nil dir means none.
func NewPostImages(dir func() string) *PostImages {
	return &PostImages{dir: dir}
}

// Load loads an uploaded image (a workshop cover or a standalone post's
// picture) from local disk only. The value must be a
// same-site /media/ path and a media directory must be configured; the file
// must sniff as JPEG or PNG. A file within Bluesky's blob limit goes out
// byte-identical; a larger one is re-encoded as a JPEG, stepping quality down
// and then scaling down until it fits (#0601). Anything else yields no
// thumbnail, with the reason, and the card is sent without one. A server-side
// URL fetch is never made.
func (pi *PostImages) Load(cover *string) (data []byte, mime, reason string) {
	dir := ""
	if pi != nil && pi.dir != nil {
		dir = pi.dir()
	}
	if cover == nil || strings.TrimSpace(*cover) == "" {
		return nil, "", ThumbReasonNoCover
	}
	if !strings.HasPrefix(*cover, "/media/") {
		return nil, "", ThumbReasonNotUploaded
	}
	if dir == "" {
		return nil, "", ThumbReasonNoStorage
	}
	name := filepath.Base(*cover)
	if name == "." || name == "/" || name == ".." || name == "" {
		return nil, "", ThumbReasonNotUploaded
	}
	full := filepath.Join(dir, name)
	fi, err := os.Stat(full)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return nil, "", ThumbReasonMissing
	}
	if fi.Size() > maxThumbSourceBytes {
		return nil, "", ThumbReasonTooBig
	}
	key := thumbKey{full, fi.Size(), fi.ModTime().UnixNano()}
	if fi.Size() > int64(bluesky.MaxThumbBytes) {
		pi.thumbs.shrinkMu.Lock()
		defer pi.thumbs.shrinkMu.Unlock()
		if r, ok := pi.thumbs.get(key); ok {
			return r.data, r.mime, r.reason
		}
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, "", ThumbReasonMissing
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxThumbSourceBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > maxThumbSourceBytes {
		return nil, "", ThumbReasonMissing
	}
	format, err := media.Sniff(raw)
	if err != nil || (format != media.FormatJPEG && format != media.FormatPNG) {
		return nil, "", ThumbReasonFormat
	}
	if len(raw) <= bluesky.MaxThumbBytes {
		if format == media.FormatJPEG {
			return raw, "image/jpeg", ""
		}
		return raw, "image/png", ""
	}
	res := shrinkToJPEG(raw)
	pi.thumbs.put(key, res)
	return res.data, res.mime, res.reason
}

// MastodonMedia uploads an image for a Mastodon post: the same bytes as the
// Bluesky thumbnail, and only with alt text (#0572). No path means no media
// and no notice; otherwise a text-only post carries a notice saying why. On
// an upload failure err is set too; logging is left to the caller.
func (pi *PostImages) MastodonMedia(ctx context.Context, masto *mastodon.Client, path, alt *string) (ids []string, notice string, err error) {
	if path == nil || strings.TrimSpace(*path) == "" {
		return nil, "", nil
	}
	if pi == nil {
		return nil, ThumbReasonNoStorage, nil
	}
	if alt == nil || strings.TrimSpace(*alt) == "" {
		return nil, MastodonNoticeNoAlt, nil
	}
	data, mime, reason := pi.Load(path)
	if data == nil {
		return nil, reason, nil
	}
	mctx, cancel := context.WithTimeout(ctx, mediaBudget)
	defer cancel()
	id, err := masto.UploadMedia(mctx, data, mime, *alt)
	if err != nil {
		return nil, MastodonNoticeUploadFailed, err
	}
	return []string{id}, "", nil
}
