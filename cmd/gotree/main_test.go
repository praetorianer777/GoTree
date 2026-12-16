package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/praetorianer777/gotree/internal/config"
	"github.com/praetorianer777/gotree/internal/db"
	"github.com/praetorianer777/gotree/internal/media"
	"github.com/praetorianer777/gotree/internal/store"
)

func TestBootstrapAdminFromFile(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(context.Background(), filepath.Join(dir, "gotree.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := store.New(conn)
	file := filepath.Join(dir, "admin-password")
	if err := os.WriteFile(file, []byte("from a secret file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AdminUser: "root", AdminPasswordFile: file}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	if err := bootstrapAdmin(ctx, st, cfg, log); err != nil {
		t.Fatal(err)
	}
	u, err := st.Authenticate(ctx, "root", "from a secret file")
	if err != nil {
		t.Fatal(err)
	}
	full, err := st.GetUser(ctx, u.ID)
	if err != nil || !full.MustChangePassword || full.Role != store.UserRoleAdmin {
		t.Errorf("bootstrap admin %+v, %v", full, err)
	}
	// Once there is an account, the file is not read again.
	if err := bootstrapAdmin(ctx, st, config.Config{AdminUser: "root", AdminPasswordFile: filepath.Join(dir, "gone")}, log); err != nil {
		t.Errorf("second start: %v", err)
	}
}

func TestBootstrapAdminRejectsAnEmptyFile(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(context.Background(), filepath.Join(dir, "gotree.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	file := filepath.Join(dir, "empty")
	if err := os.WriteFile(file, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AdminUser: "root", AdminPasswordFile: file}
	if err := bootstrapAdmin(context.Background(), store.New(conn), cfg, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil {
		t.Error("an empty password file was accepted")
	}
}

// What a crash leaves behind, a database copy or a half-written upload, is
// gone after the next start, and database copies stay in the data dir.
func TestStartupClearsTempDirs(t *testing.T) {
	cfg := config.Config{DataDir: t.TempDir()}
	files := media.Files{Root: cfg.MediaDir()}
	leftovers := []string{
		filepath.Join(cfg.TempDir(), "gotree-backup-1", "gotree.db"),
		filepath.Join(cfg.MediaDir(), "tmp", "gramps-1", "data.gramps"),
		filepath.Join(cfg.MediaDir(), "tmp", "upload-1"),
	}
	for _, p := range leftovers {
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	keep := filepath.Join(cfg.MediaDir(), "ab", "photo")
	if err := os.MkdirAll(filepath.Dir(keep), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := clearTemp(cfg, files); err != nil {
		t.Fatal(err)
	}
	for _, p := range leftovers {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s survived the start: %v", p, err)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("media file: %v", err)
	}
	fi, err := os.Stat(cfg.TempDir())
	if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Errorf("temp dir %v, %v", fi, err)
	}
	if err := clearTemp(cfg, files); err != nil {
		t.Errorf("second start: %v", err)
	}
}
