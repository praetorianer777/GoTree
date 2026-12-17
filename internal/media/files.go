// Package media stores uploaded files by content hash, detects their type,
// reads photo metadata and renders thumbnails.
package media

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

// Files is the on-disk store below Root:
//
//	Root/ab/cd/abcd…  the original, named by its SHA-256
//	Root/thumbs/…     generated thumbnails
//	Root/tmp/…        uploads in progress
type Files struct {
	Root string
}

// Stored describes a saved file.
type Stored struct {
	SHA256 string
	Size   int64
}

// ErrTooLarge is returned by Save when the upload exceeds the limit.
var ErrTooLarge = errors.New("file too large")

var shaPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Path is where the file with the given hash lives.
func (f Files) Path(sha string) (string, error) {
	if !shaPattern.MatchString(sha) {
		return "", fmt.Errorf("invalid hash %q", sha)
	}
	return filepath.Join(f.Root, sha[:2], sha[2:4], sha), nil
}

// holds counts, per stored file path, the uploads that saved the file and
// have not yet recorded or given it up. RemoveUnused leaves held files
// alone, so a failed upload cannot delete the file an identical upload is
// about to record.
var (
	holdMu sync.Mutex
	holds  = map[string]int{}
)

// Save streams r to disk, at most limit bytes. A file that is already
// stored is kept as is.
func (f Files) Save(r io.Reader, limit int64) (Stored, error) {
	st, release, err := f.SaveHeld(r, limit)
	if err == nil {
		release()
	}
	return st, err
}

// ClearTemp removes what uploads and imports left in the temp directory
// when they were cut short, such as by a crash or a restart. Call it only
// before serving requests: it does not spare files still being written.
func (f Files) ClearTemp() error {
	return os.RemoveAll(filepath.Join(f.Root, "tmp"))
}

// SaveHeld is Save for a file the caller has yet to record: it stays held
// until release is called, and RemoveUnused does not delete it meanwhile.
func (f Files) SaveHeld(r io.Reader, limit int64) (st Stored, release func(), err error) {
	tmpDir := filepath.Join(f.Root, "tmp")
	if err := os.MkdirAll(tmpDir, 0o750); err != nil {
		return Stored{}, nil, err
	}
	tmp, err := os.CreateTemp(tmpDir, "upload-*")
	if err != nil {
		return Stored{}, nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, limit+1))
	if err != nil {
		return Stored{}, nil, err
	}
	if n > limit {
		return Stored{}, nil, ErrTooLarge
	}
	if err := tmp.Sync(); err != nil {
		return Stored{}, nil, err
	}
	if err := tmp.Close(); err != nil {
		return Stored{}, nil, err
	}

	sha := hex.EncodeToString(h.Sum(nil))
	dst, _ := f.Path(sha)
	holdMu.Lock()
	defer holdMu.Unlock()
	if _, err := os.Stat(dst); err != nil {
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return Stored{}, nil, err
		}
		// Rename is atomic, so a concurrent reader never sees a partial file.
		if err := os.Rename(tmp.Name(), dst); err != nil {
			return Stored{}, nil, err
		}
	}
	holds[dst]++
	var once sync.Once
	release = func() {
		once.Do(func() {
			holdMu.Lock()
			defer holdMu.Unlock()
			if holds[dst]--; holds[dst] <= 0 {
				delete(holds, dst)
			}
		})
	}
	return Stored{SHA256: sha, Size: n}, release, nil
}

// Remove deletes a file and its thumbnails.
func (f Files) Remove(sha string) error {
	p, err := f.Path(sha)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	thumbs, _ := filepath.Glob(filepath.Join(f.Root, "thumbs", sha[:2], sha+"-*"))
	for _, t := range thumbs {
		_ = os.Remove(t)
	}
	return nil
}

// RemoveUnused deletes a file and its thumbnails unless an upload holds
// it or used, asked while no upload can save the file, reports it in use.
func (f Files) RemoveUnused(sha string, used func() (bool, error)) error {
	p, err := f.Path(sha)
	if err != nil {
		return err
	}
	holdMu.Lock()
	defer holdMu.Unlock()
	if holds[p] > 0 {
		return nil
	}
	if u, err := used(); err != nil || u {
		return err
	}
	return f.Remove(sha)
}
