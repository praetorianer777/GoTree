package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// A fresh instance reached from another machine (here: through a proxy,
// as the forwarding header shows) cannot be claimed without the code from
// the server log; on the server's own machine no code is needed.
func TestSetupFromAnotherMachineNeedsTheCode(t *testing.T) {
	ts := newServer(t, builtFrontend)
	srv := testServers[ts]
	remote := []string{"X-Forwarded-For", "203.0.113.9"}
	c := newClient(t, ts)

	_, raw := c.do("GET", "/api/auth/state", nil, remote...)
	var state authState
	if err := json.Unmarshal(raw, &state); err != nil || !state.SetupRequired || !state.SetupCodeRequired {
		t.Fatalf("remote state: %s %v", raw, err)
	}
	c.call("GET", "/api/auth/state", nil, http.StatusOK, &state)
	if state.SetupCodeRequired {
		t.Errorf("a local request must not need the setup code: %+v", state)
	}

	in := map[string]string{"username": "admin", "password": testPassword}
	if st, raw := c.do("POST", "/api/auth/setup", in, remote...); st != http.StatusForbidden || !strings.Contains(string(raw), codeSetupCode) {
		t.Fatalf("remote setup without code: %d %s", st, raw)
	}
	in["setupCode"] = "AAAA-AAAA"
	if st, raw := c.do("POST", "/api/auth/setup", in, remote...); st != http.StatusForbidden {
		t.Fatalf("remote setup with a wrong code: %d %s", st, raw)
	}
	in["setupCode"] = " " + strings.ToLower(srv.SetupCode) + " "
	if st, raw := c.do("POST", "/api/auth/setup", in, remote...); st != http.StatusOK {
		t.Fatalf("remote setup with the code: %d %s", st, raw)
	}
}

func TestSetupCodeShape(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		code := NewSetupCode()
		if len(code) != 9 || code[4] != '-' || strings.Trim(code, setupCodeAlphabet+"-") != "" {
			t.Fatalf("code %q", code)
		}
		seen[code] = true
	}
	if len(seen) < 50 {
		t.Errorf("codes repeat: %d distinct of 50", len(seen))
	}
}

// After setup, a request to /api/auth/setup is refused before anything
// else happens (even an invalid password gets 409, so it is never hashed),
// and repeated attempts are throttled like logins.
func TestSetupAfterSetupIsCheapAndThrottled(t *testing.T) {
	ts := newServer(t, builtFrontend)
	loggedIn(t, ts)
	c := newClient(t, ts)
	c.call("POST", "/api/auth/setup", map[string]string{"username": "x", "password": "short"}, http.StatusConflict, nil)
	codes := map[int]int{}
	for i := range 30 {
		st, _ := c.do("POST", "/api/auth/setup", map[string]string{"username": fmt.Sprint("x", i), "password": "0123456789abc"})
		codes[st]++
	}
	if codes[http.StatusTooManyRequests] == 0 || codes[http.StatusConflict] == 0 {
		t.Errorf("setup after setup: %v", codes)
	}
}
