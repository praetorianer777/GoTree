package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthURL(t *testing.T) {
	tests := []struct {
		addr, want string
		wantErr    bool
	}{
		{addr: ":8080", want: "http://127.0.0.1:8080/api/health"},
		{addr: "0.0.0.0:9000", want: "http://127.0.0.1:9000/api/health"},
		{addr: "[::]:9000", want: "http://127.0.0.1:9000/api/health"},
		{addr: "127.0.0.1:9000", want: "http://127.0.0.1:9000/api/health"},
		{addr: "[::1]:9000", want: "http://[::1]:9000/api/health"},
		{addr: "localhost:9000", want: "http://localhost:9000/api/health"},
		{addr: "8080", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			got, err := healthURL(tt.addr)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("want error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunHealthcheck(t *testing.T) {
	status := http.StatusOK
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	defer ts.Close()
	_, port, err := net.SplitHostPort(ts.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	t.Run("healthy via environment", func(t *testing.T) {
		if code := runHealthcheck(nil, env(map[string]string{"GOTREE_LISTEN_ADDR": ":" + port}), io.Discard); code != 0 {
			t.Errorf("exit code %d, want 0", code)
		}
	})

	t.Run("flag wins over environment", func(t *testing.T) {
		args := []string{"-listen", ":" + port}
		if code := runHealthcheck(args, env(map[string]string{"GOTREE_LISTEN_ADDR": ":1"}), io.Discard); code != 0 {
			t.Errorf("exit code %d, want 0", code)
		}
	})

	t.Run("unhealthy", func(t *testing.T) {
		status = http.StatusServiceUnavailable
		defer func() { status = http.StatusOK }()
		var out strings.Builder
		if code := runHealthcheck(nil, env(map[string]string{"GOTREE_LISTEN_ADDR": ":" + port}), &out); code != 1 {
			t.Errorf("exit code %d, want 1", code)
		}
		if !strings.Contains(out.String(), "503") {
			t.Errorf("stderr %q does not name the status", out.String())
		}
	})

	t.Run("nothing listening", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		ln.Close()
		if code := runHealthcheck(nil, env(map[string]string{"GOTREE_LISTEN_ADDR": addr}), io.Discard); code != 1 {
			t.Errorf("exit code %d, want 1", code)
		}
	})
}
