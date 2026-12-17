package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"

	// Decoders for the accepted image types.
	_ "image/gif"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"
)

// MaxPixels is the largest image, in pixels, GoTree accepts and renders.
// Decoding needs several bytes per pixel, so a small file that claims a
// huge size could exhaust memory. 150 MP leaves room for 100 MP
// medium-format cameras and stitched panoramas.
const MaxPixels = 150_000_000

// ErrTooManyPixels is returned for an image larger than MaxPixels.
var ErrTooManyPixels = fmt.Errorf("the image has more than %d megapixels", MaxPixels/1_000_000)

// rendering makes concurrent requests for the same thumbnail share one
// render instead of each decoding the full image.
var rendering singleflight.Group

// decoding bounds the pixels being decoded at once. A decoded image takes
// 4 to 8 bytes per pixel, so without a bound a gallery of large photos
// opening at once could exhaust the memory of a small server. Weighing
// renders by pixels rather than counting them lets many phone photos
// render side by side, while the largest image accepted renders alone.
var decoding = semaphore.NewWeighted(MaxPixels)

// ThumbSizes are the sizes thumbnails are rendered in (longest side).
var ThumbSizes = []int{128, 256, 512, 1024}

// Crop selects part of the displayed image, relative 0-1.
type Crop struct {
	ID         int64
	X, Y, W, H float64
}

// Thumb returns the path of a JPEG thumbnail of an image, rendering and
// caching it on first use. The image is rotated by its EXIF orientation
// and optionally cropped first.
func (f Files) Thumb(sha string, size, orientation int, crop *Crop) (string, error) {
	src, err := f.Path(sha)
	if err != nil {
		return "", err
	}
	return f.ThumbFrom(sha, size, orientation, crop, func() (io.ReadCloser, error) { return os.Open(src) })
}

// ThumbFrom is Thumb for an image that open reads, cached under the hash
// key like the thumbnails of a stored file, and removed with it by Remove.
// open is called only when the thumbnail is not cached yet, once for all
// concurrent callers, so it must not stop when one caller's request ends.
func (f Files) ThumbFrom(key string, size, orientation int, crop *Crop, open func() (io.ReadCloser, error)) (string, error) {
	if !ValidSize(size) {
		return "", fmt.Errorf("unsupported size %d", size)
	}
	if !shaPattern.MatchString(key) {
		return "", fmt.Errorf("invalid hash %q", key)
	}
	name := fmt.Sprintf("%s-%d-o%d", key, size, orientation)
	if crop != nil {
		name += fmt.Sprintf("-r%d-%.4f-%.4f-%.4f-%.4f", crop.ID, crop.X, crop.Y, crop.W, crop.H)
	}
	dst := filepath.Join(f.Root, "thumbs", key[:2], name+".jpg")
	if _, err := os.Stat(dst); err == nil {
		return dst, nil
	}
	_, err, _ := rendering.Do(dst, func() (any, error) {
		if _, err := os.Stat(dst); err == nil {
			return nil, nil
		}
		return nil, renderTo(dst, size, orientation, crop, open)
	})
	if err != nil {
		return "", err
	}
	return dst, nil
}

func renderTo(dst string, size, orientation int, crop *Crop, open func() (io.ReadCloser, error)) error {
	in, err := open()
	if err != nil {
		return err
	}
	data, err := RenderJPEG(in, size, orientation, crop)
	in.Close()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), "thumb-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Rename keeps a reader from ever seeing a half-written file.
	return os.Rename(tmp.Name(), dst)
}

// RenderJPEG decodes an image, applies its orientation and the optional
// crop, scales it to fit size × size and encodes it as JPEG. Images
// larger than MaxPixels are refused before they are decoded.
func RenderJPEG(r io.Reader, size, orientation int, crop *Crop) ([]byte, error) {
	var head bytes.Buffer
	cfg, _, err := image.DecodeConfig(io.TeeReader(r, &head))
	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if err := CheckPixels(cfg.Width, cfg.Height); err != nil {
		return nil, err
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if err := decoding.Acquire(context.Background(), pixels); err != nil {
		return nil, err
	}
	defer decoding.Release(pixels)
	img, _, err := image.Decode(io.MultiReader(&head, r))
	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	img = Orient(img, orientation)
	if crop != nil {
		b := img.Bounds()
		r := image.Rect(
			b.Min.X+int(crop.X*float64(b.Dx())), b.Min.Y+int(crop.Y*float64(b.Dy())),
			b.Min.X+int((crop.X+crop.W)*float64(b.Dx())), b.Min.Y+int((crop.Y+crop.H)*float64(b.Dy())),
		).Intersect(b)
		if r.Empty() {
			return nil, errors.New("empty crop")
		}
		img = subImage(img, r)
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > size || h > size {
		if w >= h {
			w, h = size, max(1, h*size/w)
		} else {
			w, h = max(1, w*size/h), size
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(out, out.Bounds(), img, b, draw.Src, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ValidSize tells whether thumbnails are rendered in this size.
func ValidSize(size int) bool {
	for _, s := range ThumbSizes {
		if s == size {
			return true
		}
	}
	return false
}

func subImage(img image.Image, r image.Rectangle) image.Image {
	if s, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return s.SubImage(r)
	}
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Copy(out, image.Point{}, img, r, draw.Src, nil)
	return out
}

// Orient applies an EXIF orientation, so the image looks the way the
// camera was held.
func Orient(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	ow, oh := w, h
	if o >= 5 {
		ow, oh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2: // mirrored
				dx, dy = w-1-x, y
			case 3: // rotated 180°
				dx, dy = w-1-x, h-1-y
			case 4: // mirrored vertically
				dx, dy = x, h-1-y
			case 5: // transposed
				dx, dy = y, x
			case 6: // rotated 90° clockwise
				dx, dy = h-1-y, x
			case 7: // transversed
				dx, dy = h-1-y, w-1-x
			case 8: // rotated 90° counter-clockwise
				dx, dy = y, w-1-x
			}
			out.Set(dx, dy, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

// CheckPixels returns ErrTooManyPixels for an image larger than MaxPixels.
func CheckPixels(width, height int) error {
	if width <= 0 || height <= 0 || int64(width)*int64(height) > MaxPixels {
		return ErrTooManyPixels
	}
	return nil
}

// DisplaySize returns an image's width and height as displayed, i.e.
// after its orientation is applied.
func DisplaySize(path string, orientation int) (int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, err
	}
	if orientation >= 5 {
		return cfg.Height, cfg.Width, nil
	}
	return cfg.Width, cfg.Height, nil
}
