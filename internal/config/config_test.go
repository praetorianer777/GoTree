package config

import (
	"errors"
	"flag"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		env      map[string]string
		wantDir  string
		wantAddr string
		wantErr  bool
	}{
		{name: "defaults", wantDir: "data", wantAddr: "127.0.0.1:8080"},
		{
			name:     "environment",
			env:      map[string]string{"GOTREE_DATA_DIR": "/srv/tree", "GOTREE_LISTEN_ADDR": "127.0.0.1:9000"},
			wantDir:  "/srv/tree",
			wantAddr: "127.0.0.1:9000",
		},
		{
			name:     "flags win over environment",
			args:     []string{"-data-dir", "/flag", "-listen", ":1"},
			env:      map[string]string{"GOTREE_DATA_DIR": "/env", "GOTREE_LISTEN_ADDR": ":2"},
			wantDir:  "/flag",
			wantAddr: ":1",
		},
		{name: "empty data dir", args: []string{"-data-dir", ""}, wantErr: true},
		{name: "unknown flag", args: []string{"-nope"}, wantErr: true},
		{name: "command after a flag", args: []string{"-data-dir", "/x", "reset-password", "admin"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(tt.args, env(tt.env))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("want error, got %+v", cfg)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.DataDir != tt.wantDir || cfg.ListenAddr != tt.wantAddr {
				t.Errorf("got %+v, want dir %q addr %q", cfg, tt.wantDir, tt.wantAddr)
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	if _, err := Load([]string{"-h"}, env(nil)); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h: %v, want flag.ErrHelp", err)
	}
	for _, args := range [][]string{{"-nope"}, {"-data-dir", "/x", "users"}} {
		if _, err := Load(args, env(nil)); !errors.Is(err, ErrUsage) {
			t.Errorf("%q: %v, want ErrUsage", args, err)
		}
	}
}

func TestDBPath(t *testing.T) {
	cfg := Config{DataDir: "/x"}
	if got, want := cfg.DBPath(), filepath.Join("/x", "gotree.db"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTrustedProxies(t *testing.T) {
	cfg, err := Load(nil, env(map[string]string{"GOTREE_TRUSTED_PROXIES": " 10.0.0.0/8, 192.168.1.7 ,fd00::/8,::ffff:172.16.0.0/108"}))
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.168.1.7/32"),
		netip.MustParsePrefix("fd00::/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
	}
	if !reflect.DeepEqual(cfg.TrustedProxies, want) {
		t.Errorf("got %v, want %v", cfg.TrustedProxies, want)
	}
	if _, err := Load(nil, env(map[string]string{"GOTREE_TRUSTED_PROXIES": "10.0.0.0/33"})); err == nil {
		t.Error("an invalid range was accepted")
	}
	if cfg, _ := Load(nil, env(nil)); len(cfg.TrustedProxies) != 0 {
		t.Errorf("default %v", cfg.TrustedProxies)
	}
}

func TestAdminPasswordFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(file, []byte("from a file\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(nil, env(map[string]string{"GOTREE_ADMIN_PASSWORD_FILE": file}))
	if err != nil {
		t.Fatal(err)
	}
	if pw, err := cfg.ReadAdminPassword(); err != nil || pw != "from a file" {
		t.Errorf("password %q, %v", pw, err)
	}
	if _, err := Load(nil, env(map[string]string{"GOTREE_ADMIN_PASSWORD_FILE": file, "GOTREE_ADMIN_PASSWORD": "x"})); err == nil {
		t.Error("both settings were accepted")
	}
	cfg.AdminPasswordFile = filepath.Join(t.TempDir(), "missing")
	if _, err := cfg.ReadAdminPassword(); err == nil {
		t.Error("a missing file was accepted")
	}
}
