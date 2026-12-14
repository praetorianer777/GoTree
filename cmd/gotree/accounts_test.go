package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/praetorianer777/gotree/internal/db"
	"github.com/praetorianer777/gotree/internal/store"
)

func randomPassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// dataDir creates an instance with an admin and a second user, and keeps
// the database open the whole test, like a running server would.
func dataDir(t *testing.T) (string, *store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(context.Background(), filepath.Join(dir, "gotree.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := store.New(conn)
	password := randomPassword(t)
	if _, err := st.Setup(context.Background(), store.SetupInput{Username: "admin", Password: password}); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO users (username, display_name, password_hash, created_at, updated_at) VALUES ('ada', 'Ada Example', 'x', '2026-01-01T00:00:00Z', '')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO users (username, display_name, password_hash, kind, disabled_at, created_at, updated_at) VALUES ('diary', 'Voice diary', '', 'service', '2026-01-02T00:00:00Z', '2026-01-01T00:00:00Z', '')`); err != nil {
		t.Fatal(err)
	}
	return dir, st, password
}

type cliRun struct {
	code           int
	stdout, stderr string
}

func runCLI(t *testing.T, dir, stdin string, typed []string, args ...string) cliRun {
	t.Helper()
	var out, errOut strings.Builder
	c := cli{
		getenv: func(k string) string {
			if k == "GOTREE_DATA_DIR" {
				return dir
			}
			return ""
		},
		stdin:  strings.NewReader(stdin),
		stdout: &out,
		stderr: &errOut,
	}
	if typed != nil {
		c.readPassword = func(string) (string, error) {
			if len(typed) == 0 {
				return "", errors.New("no more input")
			}
			p := typed[0]
			typed = typed[1:]
			return p, nil
		}
	}
	var code int
	switch args[0] {
	case "reset-password":
		code = c.runResetPassword(args[1:])
	case "users":
		code = c.runUsers(args[1:])
	}
	return cliRun{code, out.String(), errOut.String()}
}

func TestResetPasswordFromStdin(t *testing.T) {
	dir, st, old := dataDir(t)
	ctx := context.Background()
	u, err := st.Authenticate(ctx, "admin", old)
	if err != nil {
		t.Fatal(err)
	}
	session, err := st.CreateSession(ctx, u.ID, "test")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := st.SessionByToken(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := st.CreateAPIToken(ctx, sess.Actor(), store.APITokenInput{Name: "Script", Scopes: []store.Scope{"persons:read"}})
	if err != nil {
		t.Fatal(err)
	}

	fresh := randomPassword(t)
	r := runCLI(t, dir, fresh+"\n", nil, "reset-password", "ADMIN", "-stdin")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "revoked their API tokens (1)") {
		t.Errorf("output %q", r.stdout)
	}
	if _, err := st.SessionByAPIToken(ctx, tok.Token); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("token survived: %v", err)
	}
	if strings.Contains(r.stdout+r.stderr, fresh) {
		t.Error("the password was printed")
	}
	if _, err := st.Authenticate(ctx, "admin", fresh); err != nil {
		t.Errorf("new password: %v", err)
	}
	if _, err := st.Authenticate(ctx, "admin", old); !errors.Is(err, store.ErrBadCredentials) {
		t.Errorf("old password: %v", err)
	}
	if _, err := st.SessionByToken(ctx, session); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("session survived: %v", err)
	}
}

func TestResetPasswordFromTerminal(t *testing.T) {
	dir, st, _ := dataDir(t)
	ctx := context.Background()
	fresh := randomPassword(t)

	r := runCLI(t, dir, "", []string{fresh, fresh + "x"}, "reset-password", "ada")
	if r.code != 1 || !strings.Contains(r.stderr, "do not match") {
		t.Fatalf("mismatch: exit %d, %q", r.code, r.stderr)
	}
	if _, err := st.Authenticate(ctx, "ada", fresh); err == nil {
		t.Fatal("a mismatched password was set")
	}

	r = runCLI(t, dir, "", []string{"short"}, "reset-password", "ada")
	if r.code != 1 || !strings.Contains(r.stderr, "at least 10") {
		t.Fatalf("short: exit %d, %q", r.code, r.stderr)
	}

	r = runCLI(t, dir, "", []string{fresh, fresh}, "reset-password", "ada")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	u, err := st.Authenticate(ctx, "ada", fresh)
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != store.UserRoleUser {
		t.Errorf("role %q changed without -admin", u.Role)
	}
}

func TestResetPasswordAdmin(t *testing.T) {
	dir, st, _ := dataDir(t)
	fresh := randomPassword(t)
	r := runCLI(t, dir, fresh, nil, "reset-password", "-admin", "-stdin", "ada")
	if r.code != 0 || !strings.Contains(r.stdout, "administrator") {
		t.Fatalf("exit %d: %s %s", r.code, r.stdout, r.stderr)
	}
	u, err := st.Authenticate(context.Background(), "ada", fresh)
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != store.UserRoleAdmin {
		t.Errorf("role %q, want admin", u.Role)
	}
}

func TestResetPasswordRefuses(t *testing.T) {
	dir, _, _ := dataDir(t)
	tests := []struct {
		name  string
		stdin string
		args  []string
		code  int
		want  string
	}{
		{"no terminal", "", []string{"reset-password", "ada"}, 1, "-stdin"},
		{"unknown user", "", []string{"reset-password", "nobody", "-stdin"}, 1, "gotree users"},
		{"password as argument", "", []string{"reset-password", "ada", "hunter2hunter2"}, 2, "usage"},
		{"no username", "", []string{"reset-password", "-stdin"}, 2, "usage"},
		{"empty stdin", "\n", []string{"reset-password", "ada", "-stdin"}, 1, "no password"},
		{"too long", strings.Repeat("x", 73), []string{"reset-password", "ada", "-stdin"}, 1, "72 bytes"},
		{"unknown flag", "", []string{"reset-password", "-force", "ada"}, 2, "not defined"},
		{"service account", "irrelevant-password\n", []string{"reset-password", "diary", "-stdin"}, 1, "service account"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := runCLI(t, dir, tt.stdin, nil, tt.args...)
			if r.code != tt.code || !strings.Contains(r.stderr, tt.want) {
				t.Errorf("exit %d, stderr %q; want %d and %q", r.code, r.stderr, tt.code, tt.want)
			}
		})
	}
}

func TestCommandsNeedAnExistingDatabase(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"users"}, {"reset-password", "admin", "-stdin"}} {
		r := runCLI(t, dir, "irrelevant-password\n", nil, args...)
		if r.code != 1 || !strings.Contains(r.stderr, "no GoTree database") {
			t.Errorf("%v: exit %d, %q", args, r.code, r.stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "gotree.db")); !os.IsNotExist(err) {
		t.Errorf("a database was created: %v", err)
	}
}

func TestUsersCommand(t *testing.T) {
	dir, st, password := dataDir(t)
	other := t.TempDir()
	ctx := context.Background()
	u, err := st.Authenticate(ctx, "admin", password)
	if err != nil {
		t.Fatal(err)
	}
	st.Now = func() time.Time { return time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC) }
	if _, err := st.CreateSession(ctx, u.ID, "test"); err != nil {
		t.Fatal(err)
	}

	r := runCLI(t, other, "", nil, "users", "-data-dir", dir)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 4 {
		t.Fatalf("output:\n%s", r.stdout)
	}
	for i, want := range [][]string{
		{"USERNAME", "NAME", "KIND", "ROLE", "STATUS", "LAST SIGN-IN"},
		{"ada", "Ada Example", "person", "user", "active", "never"},
		{"admin", "-", "person", "admin", "active", "2026-12-01 09:30 UTC"},
		{"diary", "Voice diary", "service", "user", "disabled", "never"},
	} {
		for _, w := range want {
			if !strings.Contains(lines[i], w) {
				t.Errorf("line %d %q lacks %q", i, lines[i], w)
			}
		}
	}

	if r := runCLI(t, dir, "", nil, "users", "extra"); r.code != 2 {
		t.Errorf("extra argument: exit %d", r.code)
	}
}
