package guideposts

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/brennanMKE/OpenCircuitSF/internal/media"
)

// Image is a standalone post's picture (#0780): a /media/ path and its alt
// text.
type Image struct{ Path, Alt string }

// MaxImageAltChars is the longest alt text a standalone post's image may
// carry, in characters (#0780); guide_posts_image_check enforces it too.
const MaxImageAltChars = 1500

// The image errors reach the caller as written, as ErrBadLinkURL's does, so
// they carry no package prefix (#0780).
var (
	ErrBadImagePath    = errors.New("image_path must be a /media/… JPEG or PNG path from create_media_upload")
	ErrImageAltMissing = errors.New("image_alt is required with an image: describe the picture for people who can't see it")
	ErrImageAltTooLong = errors.New("image_alt is at most 1500 characters")
	ErrImageNotFound   = errors.New("no such image in the media folder; upload it first with create_media_upload")
	ErrImageFormat     = errors.New("the image must be a JPEG or PNG")
	ErrNoMediaDir      = errors.New("this server has no media folder set up")
)

var imagePathPattern = regexp.MustCompile(`^/media/[A-Za-z0-9][A-Za-z0-9._-]*\.(?:jpg|jpeg|png)$`)

// NormalizeImage trims img's fields and checks them (#0780): the path must
// be a /media/ JPEG or PNG path of at most 255 bytes, and the alt text must
// be non-blank and at most MaxImageAltChars characters.
func NormalizeImage(img Image) (Image, error) {
	img.Path = strings.TrimSpace(img.Path)
	img.Alt = strings.TrimSpace(img.Alt)
	if img.Path == "" || len(img.Path) > 255 || !imagePathPattern.MatchString(img.Path) {
		return Image{}, ErrBadImagePath
	}
	if img.Alt == "" {
		return Image{}, ErrImageAltMissing
	}
	if utf8.RuneCountInString(img.Alt) > MaxImageAltChars {
		return Image{}, ErrImageAltTooLong
	}
	return img, nil
}

// CheckImageFile reports whether path, already normalized by NormalizeImage,
// names a non-empty JPEG or PNG file in the media folder dir (#0780).
func CheckImageFile(dir, path string) error {
	if dir == "" {
		return ErrNoMediaDir
	}
	full := filepath.Join(dir, filepath.Base(path))
	fi, err := os.Stat(full)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return ErrImageNotFound
	}
	f, err := os.Open(full)
	if err != nil {
		return ErrImageNotFound
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	format, err := media.Sniff(head[:n])
	if err != nil || (format != media.FormatJPEG && format != media.FormatPNG) {
		return ErrImageFormat
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
