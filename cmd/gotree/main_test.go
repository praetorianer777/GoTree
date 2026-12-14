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
