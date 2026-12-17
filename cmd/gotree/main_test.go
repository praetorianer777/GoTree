package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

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

func TestConfigFailure(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, tt := range []struct {
		args []string
		want int
	}{
		{[]string{"-h"}, 0},
		{[]string{"-nope"}, 2},
		{[]string{"-data-dir", "/x", "reset-password", "admin"}, 2},
	} {
		_, err := config.Load(tt.args, func(string) string { return "" })
		if err == nil {
			t.Errorf("%q started the server", tt.args)
			continue
		}
		if got := configFailure(err, log); got != tt.want {
			t.Errorf("%q: exit %d, want %d", tt.args, got, tt.want)
		}
	}
}

// startServe runs serve with a handler that blocks until release is
// closed, and returns once a request is inside it.
func startServe(t *testing.T, grace time.Duration) (sigs chan os.Signal, release chan struct{}, result chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{})
	release = make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})}
	sigs = make(chan os.Signal, 2)
	result = make(chan error, 1)
	go func() { result <- serve(srv, ln, sigs, grace, slog.New(slog.NewTextHandler(io.Discard, nil))) }()
	go func() {
		if resp, err := http.Get("http://" + ln.Addr().String()); err == nil {
			resp.Body.Close()
		}
	}()
	<-entered
	return sigs, release, result
}

func TestServeWaitsForRunningRequests(t *testing.T) {
	sigs, release, result := startServe(t, time.Minute)
	sigs <- os.Interrupt
	select {
	case err := <-result:
		t.Fatalf("returned before the request finished: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-result:
		if err != nil {
			t.Errorf("shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no return after the request finished")
	}
}

func TestServeStopsOnSecondSignal(t *testing.T) {
	sigs, release, result := startServe(t, time.Minute)
	defer close(release)
	sigs <- os.Interrupt
	time.Sleep(100 * time.Millisecond)
	sigs <- syscall.SIGTERM
	select {
	case err := <-result:
		if err == nil {
			t.Error("a forced stop reported a clean shutdown")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a second signal did not stop the server")
	}
}
