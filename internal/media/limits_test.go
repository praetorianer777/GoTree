package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// pngClaiming is a tiny PNG whose header claims the given size.
func pngClaiming(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	binary.BigEndian.PutUint32(data[16:], uint32(w))
	binary.BigEndian.PutUint32(data[20:], uint32(h))
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

func TestCheckPixels(t *testing.T) {
	for _, c := range []struct {
		w, h int
		ok   bool
	}{
		{8192, 6144, true},  // 50 MP camera
		{11648, 8736, true}, // 102 MP medium format
		{30000, 30000, false},
		{0, 10, false},
	} {
		if err := CheckPixels(c.w, c.h); (err == nil) != c.ok {
			t.Errorf("%dx%d: %v", c.w, c.h, err)
		}
	}
}

func TestRenderRefusesPixelBombs(t *testing.T) {
	bomb := pngClaiming(t, 30000, 30000)
	if len(bomb) > 200 {
		t.Fatalf("bomb is %d bytes", len(bomb))
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := RenderJPEG(bytes.NewReader(bomb), 128, 1, nil)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrTooManyPixels) {
		t.Errorf("err %v, want ErrTooManyPixels", err)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 16<<20 {
		t.Errorf("refusing the bomb allocated %d MB", grew>>20)
	}

	f := Files{Root: t.TempDir()}
	stored, err := f.Save(bytes.NewReader(bomb), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Thumb(stored.SHA256, 128, 1, nil); !errors.Is(err, ErrTooManyPixels) {
		t.Errorf("thumb: err %v", err)
	}
}

func TestThumbRendersOnce(t *testing.T) {
	f := Files{Root: t.TempDir()}
	img := encodeJPEG(t, 400, 300)
	key := "ab" + string(bytes.Repeat([]byte("0"), 62))
	var opens atomic.Int32
	unblock := make(chan struct{})
	open := func() (io.ReadCloser, error) {
		opens.Add(1)
		<-unblock
		return io.NopCloser(bytes.NewReader(img)), nil
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := f.ThumbFrom(key, 256, 1, nil, open); err != nil {
				t.Error(err)
			}
		})
	}
	time.Sleep(50 * time.Millisecond)
	close(unblock)
	wg.Wait()
	if n := opens.Load(); n != 1 {
		t.Errorf("the image was opened %d times", n)
	}
}

func TestRemoveUnusedLeavesHeldFiles(t *testing.T) {
	f := Files{Root: t.TempDir()}
	unused := func() (bool, error) { return false, nil }
	stored, release, err := f.SaveHeld(bytes.NewReader([]byte("data")), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := f.Path(stored.SHA256)
	exists := func() bool {
		_, err := os.Stat(p)
		return err == nil
	}
	if err := f.RemoveUnused(stored.SHA256, unused); err != nil || !exists() {
		t.Fatalf("a held file was removed: %v", err)
	}
	release()
	release()
	if err := f.RemoveUnused(stored.SHA256, func() (bool, error) { return true, nil }); err != nil || !exists() {
		t.Fatalf("a used file was removed: %v", err)
	}
	if err := f.RemoveUnused(stored.SHA256, unused); err != nil || exists() {
		t.Fatalf("an unused file was kept: %v", err)
	}
}

// Renders wait while the pixels already being decoded add up to MaxPixels,
// so a burst of large images cannot exhaust memory together.
func TestRenderWaitsForDecodingBudget(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if err := decoding.Acquire(t.Context(), MaxPixels-63); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := RenderJPEG(bytes.NewReader(buf.Bytes()), 128, 1, nil)
		done <- err
	}()
	select {
	case err := <-done:
		decoding.Release(MaxPixels - 63)
		t.Fatalf("rendered past the budget: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	decoding.Release(MaxPixels - 63)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the render did not start once the budget was free")
	}
}
