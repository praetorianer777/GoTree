package db

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestOpenMigratesAndReopens(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	conn, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := SchemaVersion(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	if v < 1 {
		t.Fatalf("schema version %d, want >= 1", v)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO app_meta (key, value) VALUES ('k', 'v')`); err != nil {
		t.Fatal(err)
	}
	conn.Close()

	// A second open must find the schema in place and the data intact.
	conn, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var got string
	if err := conn.QueryRowContext(ctx, `SELECT value FROM app_meta WHERE key = 'k'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "v" {
		t.Errorf("got %q, want %q", got, "v")
	}
}

func TestDatabaseFilesAreOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix file modes")
	}
	ctx := context.Background()
	dir := t.TempDir()
	fresh := filepath.Join(dir, "fresh.db")
	old := filepath.Join(dir, "old.db")
	for _, p := range []string{old, old + "-wal", old + "-shm"} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{fresh, old} {
		conn, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, `INSERT INTO app_meta (key, value) VALUES ('k', 'v')`); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{path, path + "-wal", path + "-shm"} {
			fi, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			if mode := fi.Mode().Perm(); mode != 0o600 {
				t.Errorf("%s: mode %o, want 600", filepath.Base(p), mode)
			}
		}
		conn.Close()
	}
}

func TestPragmasApplyToEveryConnection(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(3)

	// Hold several connections at once so the pool has to open new ones.
	for i := range 3 {
		c, err := conn.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		var fk int
		if err := c.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if fk != 1 {
			t.Errorf("connection %d: foreign_keys = %d, want 1", i, fk)
		}
		var mode string
		if err := c.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
			t.Fatal(err)
		}
		if mode != "wal" {
			t.Errorf("connection %d: journal_mode = %q, want wal", i, mode)
		}
	}
}

func TestOpenPathWithSpecialCharacters(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	a, err := Open(ctx, filepath.Join(base, "family #1", "tree?.db"))
	if err == nil {
		t.Fatal("a missing directory should fail")
	}
	_ = a
	dir := filepath.Join(base, "family #1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	conn, err := Open(ctx, filepath.Join(dir, "tree?.db"))
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if _, err := os.Stat(filepath.Join(dir, "tree?.db")); err != nil {
		t.Errorf("database not created at the exact path: %v", err)
	}
}

// Migration 9 rebuilds media_links and citation_links; links made before
// must survive it.
func TestHeirloomMigrationKeepsLinks(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO trees (id, name, created_at, updated_at) VALUES (1, 't', '', '')`,
		`INSERT INTO persons (id, tree_id, created_at, updated_at) VALUES (1, 1, '', '')`,
		`INSERT INTO sources (id, tree_id, title, created_at, updated_at) VALUES (1, 1, 's', '', '')`,
		`INSERT INTO citations (id, tree_id, source_id, created_at, updated_at) VALUES (1, 1, 1, '', '')`,
		`INSERT INTO citation_links (citation_id, entity_type, entity_id, field) VALUES (1, 'person', 1, 'name')`,
		`INSERT INTO media (id, tree_id, sha256, mime, kind, size, original_name, created_at, updated_at) VALUES (1, 1, printf('%064d', 0), 'image/jpeg', 'image', 1, 'a.jpg', '', '')`,
		`INSERT INTO media_links (media_id, entity_type, entity_id, sort_order) VALUES (1, 'person', 1, 3)`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	var field string
	var sort int
	if err := conn.QueryRowContext(ctx, `SELECT field FROM citation_links WHERE citation_id = 1`).Scan(&field); err != nil || field != "name" {
		t.Errorf("citation link: %q %v", field, err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT sort_order FROM media_links WHERE media_id = 1`).Scan(&sort); err != nil || sort != 3 {
		t.Errorf("media link: %d %v", sort, err)
	}
	// The triggers are back: deleting the person removes both links.
	if _, err := conn.ExecContext(ctx, `DELETE FROM persons WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = conn.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM citation_links) + (SELECT count(*) FROM media_links)`).Scan(&n)
	if n != 0 {
		t.Errorf("%d links left after deleting the person", n)
	}
}

// Migration 10 rebuilds media_links and citation_links again, now with
// heirloom links in them.
func TestStoryMigrationKeepsLinks(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 9); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO trees (id, name, created_at, updated_at) VALUES (1, 't', '', '')`,
		`INSERT INTO heirlooms (id, tree_id, name, created_at, updated_at) VALUES (1, 1, 'Ring', '', '')`,
		`INSERT INTO sources (id, tree_id, title, created_at, updated_at) VALUES (1, 1, 's', '', '')`,
		`INSERT INTO citations (id, tree_id, source_id, created_at, updated_at) VALUES (1, 1, 1, '', '')`,
		`INSERT INTO citation_links (citation_id, entity_type, entity_id) VALUES (1, 'heirloom', 1)`,
		`INSERT INTO media (id, tree_id, sha256, mime, kind, size, original_name, created_at, updated_at) VALUES (1, 1, printf('%064d', 0), 'image/jpeg', 'image', 1, 'a.jpg', '', '')`,
		`INSERT INTO media_links (media_id, entity_type, entity_id, sort_order) VALUES (1, 'heirloom', 1, 2)`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = conn.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM citation_links) + (SELECT count(*) FROM media_links WHERE sort_order = 2)`).Scan(&n)
	if n != 2 {
		t.Fatalf("%d of 2 links survived", n)
	}
	for _, q := range []string{
		`INSERT INTO stories (id, tree_id, title, created_at, updated_at) VALUES (1, 1, 'Story', '', '')`,
		`INSERT INTO media_links (media_id, entity_type, entity_id) VALUES (1, 'story', 1)`,
		`INSERT INTO citation_links (citation_id, entity_type, entity_id) VALUES (1, 'story', 1)`,
		`DELETE FROM heirlooms WHERE id = 1`,
		`DELETE FROM stories WHERE id = 1`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = conn.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM citation_links) + (SELECT count(*) FROM media_links)`).Scan(&n)
	if n != 0 {
		t.Errorf("%d links left after deleting the heirloom and the story", n)
	}
}

// Migration 11 adds a column to change_log; going down must drop it again
// without losing the log.
func TestAPITokenMigrationGoesDownAndUp(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash, created_at, updated_at) VALUES (1, 'u', 'x', '', '')`,
		`INSERT INTO trees (id, name, created_at, updated_at) VALUES (1, 't', '', '')`,
		`INSERT INTO api_tokens (user_id, tree_id, name, token_hash, scopes, created_at) VALUES (1, 1, 'app', x'00', 'persons:read', '')`,
		`INSERT INTO change_log (tree_id, user_id, token_name, entity_type, entity_id, action, at) VALUES (1, 1, 'app', 'person', 1, 'create', '')`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := provider.DownTo(ctx, 10); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM change_log`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("change_log after down: %d rows, %v", n, err)
	}
	if _, err := conn.ExecContext(ctx, `SELECT token_name FROM change_log`); err == nil {
		t.Error("token_name survived the down migration")
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM api_tokens`).Scan(&n); err != nil || n != 0 {
		t.Errorf("api_tokens after up: %d rows, %v", n, err)
	}
}

// Migration 12 rebuilds media_regions; face tags and the portraits cropped
// to them must survive it, in both directions.
func TestImmichMigrationKeepsPortraits(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 11); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO trees (id, name, created_at, updated_at) VALUES (1, 't', '', '')`,
		`INSERT INTO persons (id, tree_id, created_at, updated_at) VALUES (1, 1, '', '')`,
		`INSERT INTO media (id, tree_id, sha256, mime, kind, size, original_name, created_at, updated_at) VALUES (1, 1, printf('%064d', 0), 'image/jpeg', 'image', 1, 'a.jpg', '', '')`,
		`INSERT INTO media_regions (id, media_id, person_id, x, y, w, h, source) VALUES (7, 1, 1, 0.1, 0.1, 0.2, 0.2, 'xmp')`,
		`UPDATE persons SET portrait_media_id = 1, portrait_region_id = 7 WHERE id = 1`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	check := func(when string) {
		t.Helper()
		var region sql.NullInt64
		if err := conn.QueryRowContext(ctx, `SELECT portrait_region_id FROM persons WHERE id = 1`).Scan(&region); err != nil || region.Int64 != 7 {
			t.Errorf("%s: portrait region %v %v", when, region, err)
		}
		var person int64
		if err := conn.QueryRowContext(ctx, `SELECT person_id FROM media_regions WHERE id = 7`).Scan(&person); err != nil || person != 1 {
			t.Errorf("%s: region person %d %v", when, person, err)
		}
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	check("up")
	if _, err := conn.ExecContext(ctx, `INSERT INTO media_regions (media_id, x, y, w, h, source) VALUES (1, 0.5, 0.5, 0.1, 0.1, 'immich')`); err != nil {
		t.Fatalf("immich face tag: %v", err)
	}
	if _, err := provider.DownTo(ctx, 11); err != nil {
		t.Fatal(err)
	}
	check("down")
}

// Migration 13 adds stories.external_id with a unique index per tree;
// going down must keep the stories.
func TestStoryExternalIDMigration(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, q := range []string{
		`INSERT INTO trees (id, name, created_at, updated_at) VALUES (1, 't', '', ''), (2, 'u', '', '')`,
		`INSERT INTO stories (tree_id, title, external_id, created_at, updated_at) VALUES (1, 'a', 'x', '', ''), (2, 'b', 'x', '', '')`,
		`INSERT INTO stories (tree_id, title, created_at, updated_at) VALUES (1, 'c', '', ''), (1, 'd', '', '')`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO stories (tree_id, title, external_id, created_at, updated_at) VALUES (1, 'e', 'x', '', '')`); err == nil {
		t.Error("two stories of one tree share an external id")
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO stories (tree_id, title, external_id, created_at, updated_at) VALUES (1, 'f', '', '', '')`); err == nil {
		t.Error("an empty external id is stored")
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 12); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM stories`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("stories after down: %d, %v", n, err)
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
}

// Migration 14 adds the timed transcript and voices of recordings; going
// down drops them and keeps the recordings.
func TestMediaSegmentsMigration(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, q := range []string{
		`INSERT INTO trees (id, name, created_at, updated_at) VALUES (1, 't', '', '')`,
		`INSERT INTO persons (id, tree_id, created_at, updated_at) VALUES (1, 1, '', '')`,
		`INSERT INTO media (id, tree_id, sha256, mime, kind, size, created_at, updated_at) VALUES (1, 1, printf('%064d', 0), 'audio/webm', 'audio', 1, '', '')`,
		`INSERT INTO media_segments (media_id, idx, start_ms, end_ms, text, speaker_person_id) VALUES (1, 0, 0, 1000, 'Hello', 1)`,
		`INSERT INTO media_voices (media_id, person_id) VALUES (1, 1)`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for _, q := range []string{
		`INSERT INTO media_segments (media_id, idx, start_ms, end_ms, text) VALUES (1, 1, 2000, 1000, 'backwards')`,
		`INSERT INTO media_segments (media_id, idx, start_ms, end_ms, text) VALUES (1, 2, 0, 1000, '')`,
		`INSERT INTO media_segments (media_id, idx, start_ms, end_ms, text) VALUES (1, 0, 0, 1000, 'same index')`,
	} {
		if _, err := conn.ExecContext(ctx, q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM persons WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var speaker sql.NullInt64
	var voices int
	if err := conn.QueryRowContext(ctx, `SELECT speaker_person_id, (SELECT count(*) FROM media_voices) FROM media_segments`).Scan(&speaker, &voices); err != nil || speaker.Valid || voices != 0 {
		t.Errorf("after deleting the speaker: %v, %d voices, %v", speaker, voices, err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 13); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `SELECT 1 FROM media_segments`); err == nil {
		t.Error("media_segments survived the down migration")
	}
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM media`).Scan(&n); err != nil || n != 1 {
		t.Errorf("media after down: %d, %v", n, err)
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
}

// Migration 15 records the last sign-in, guessed from live sessions for
// accounts that signed in before.
func TestLastLoginMigration(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 14); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash, created_at, updated_at) VALUES (1, 'a', 'x', '', ''), (2, 'b', 'x', '', '')`,
		`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (x'01', 1, '2026-01-01T00:00:00Z', '', ''), (x'02', 1, '2026-02-01T00:00:00Z', '', '')`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	var a, b sql.NullString
	if err := conn.QueryRowContext(ctx, `SELECT (SELECT last_login_at FROM users WHERE id = 1), (SELECT last_login_at FROM users WHERE id = 2)`).Scan(&a, &b); err != nil {
		t.Fatal(err)
	}
	if a.String != "2026-02-01T00:00:00Z" || b.Valid {
		t.Errorf("last logins %v, %v", a, b)
	}
	if _, err := provider.DownTo(ctx, 14); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
}

// Migration 16 adds account kinds, disabling and account links, and lets
// change log entries go without a tree; going down drops those entries.
func TestUserManagementMigration(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, q := range []string{
		`INSERT INTO trees (id, name, created_at, updated_at) VALUES (1, 't', '', '')`,
		`INSERT INTO users (id, username, password_hash, kind, created_at, updated_at) VALUES (1, 'app', '', 'service', '', '')`,
		`INSERT INTO account_links (user_id, token_hash, purpose, created_at, expires_at) VALUES (1, x'01', 'invite', '', '')`,
		`INSERT INTO change_log (tree_id, entity_type, entity_id, action, at) VALUES (1, 'person', 1, 'create', ''), (NULL, 'user', 1, 'create', '')`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for _, q := range []string{
		`UPDATE users SET kind = 'robot'`,
		`INSERT INTO account_links (user_id, token_hash, purpose, created_at, expires_at) VALUES (1, x'02', 'invite', '', '')`,
		`UPDATE account_links SET purpose = 'other'`,
	} {
		if _, err := conn.ExecContext(ctx, q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 15); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM change_log`).Scan(&n); err != nil || n != 1 {
		t.Errorf("change log after down: %d, %v", n, err)
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM change_log WHERE tree_id = 1`).Scan(&n); err != nil || n != 1 {
		t.Errorf("change log after up: %d, %v", n, err)
	}
}

// Migration 17 turns token roles into scopes: read tokens read everything,
// edit tokens change everything, and both keep seeing private data. Going
// down only makes an edit token of one that could change everything.
func TestTokenScopesMigration(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash, created_at, updated_at) VALUES (1, 'u', 'x', '', '')`,
		`INSERT INTO trees (id, name, created_at, updated_at) VALUES (1, 't', '', '')`,
		`INSERT INTO api_tokens (id, user_id, tree_id, name, token_hash, role, created_at) VALUES (1, 1, 1, 'r', x'01', 'read', ''), (2, 1, 1, 'e', x'02', 'edit', '')`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	want := map[int]string{
		1: "changes:read events:read export:read families:read heirlooms:read media:read persons:read places:read research:read sources:read stories:read tree:read",
		2: "changes:read events:write export:read families:write heirlooms:write import:write media:write persons:write places:write research:write sources:write stories:write tree:write",
	}
	for id, scopes := range want {
		var got string
		var private, own bool
		if err := conn.QueryRowContext(ctx, `SELECT scopes, private, own_only FROM api_tokens WHERE id = ?`, id).Scan(&got, &private, &own); err != nil {
			t.Fatal(err)
		}
		if got != scopes || !private || own {
			t.Errorf("token %d: scopes %q, private %v, own only %v", id, got, private, own)
		}
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO api_tokens (user_id, tree_id, name, token_hash, scopes, created_at) VALUES (1, 1, 'app', x'03', 'stories:write', '')`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	var roles string
	if err := conn.QueryRowContext(ctx, `SELECT group_concat(role, ' ') FROM (SELECT role FROM api_tokens ORDER BY id)`).Scan(&roles); err != nil {
		t.Fatal(err)
	}
	if roles != "read edit read" {
		t.Errorf("roles after down: %q", roles)
	}
}

// Migration 19 adds tree:read to tokens made with the old companion app
// preset, and only to those.
func TestCompanionTreeReadMigration(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 18); err != nil {
		t.Fatal(err)
	}
	const old = "media:write persons:read stories:write"
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash, created_at, updated_at) VALUES (1, 'u', 'x', '', '')`,
		`INSERT INTO trees (id, name, created_at, updated_at) VALUES (1, 't', '', '')`,
		`INSERT INTO api_tokens (id, user_id, tree_id, name, token_hash, scopes, private, own_only, created_at) VALUES
			(1, 1, 1, 'companion', x'01', '` + old + `', 0, 1, ''),
			(2, 1, 1, 'with private', x'02', '` + old + `', 1, 1, ''),
			(3, 1, 1, 'not own only', x'03', '` + old + `', 0, 0, ''),
			(4, 1, 1, 'fewer', x'04', 'media:write stories:write', 0, 1, ''),
			(5, 1, 1, 'more', x'05', 'media:write persons:read places:read stories:write', 0, 1, '')`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	scopes := func() map[int]string {
		t.Helper()
		rows, err := conn.QueryContext(ctx, `SELECT id, scopes FROM api_tokens`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[int]string{}
		for rows.Next() {
			var id int
			var s string
			if err := rows.Scan(&id, &s); err != nil {
				t.Fatal(err)
			}
			out[id] = s
		}
		return out
	}
	before := scopes()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	after := scopes()
	if after[1] != old+" tree:read" {
		t.Errorf("companion token: %q", after[1])
	}
	for id := 2; id <= 5; id++ {
		if after[id] != before[id] {
			t.Errorf("token %d changed: %q to %q", id, before[id], after[id])
		}
	}
	if _, err := provider.DownTo(ctx, 18); err != nil {
		t.Fatal(err)
	}
	if got := scopes(); got[1] != old {
		t.Errorf("companion token after down: %q", got[1])
	}
}

// An install bootstrapped from GOTREE_ADMIN_PASSWORD before v0.4.0 must not
// have the only administrator's password expire; a temporary password an
// administrator gave out still does.
func TestBootstrapAdminPasswordDoesNotExpire(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 17); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"admin", "second", "ada"} {
		if _, err := conn.ExecContext(ctx, `INSERT INTO users (username, display_name, password_hash, role, must_change_password, created_at, updated_at)
			VALUES (?, '', 'x', iif(? = 'ada', 'user', 'admin'), 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, name, name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"admin": false, "second": true, "ada": true} {
		var exp sql.NullString
		if err := conn.QueryRowContext(ctx, `SELECT password_expires_at FROM users WHERE username = ?`, name).Scan(&exp); err != nil {
			t.Fatal(err)
		}
		if exp.Valid != want {
			t.Errorf("%s: password_expires_at = %v, want set = %v", name, exp, want)
		}
	}
}
