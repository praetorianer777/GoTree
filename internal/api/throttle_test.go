package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testThrottle() (*loginThrottle, *time.Time) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	th := newLoginThrottle()
	th.now = func() time.Time { return now }
	return th, &now
}

func fail(t *testing.T, th *loginThrottle, ip, user string) {
	t.Helper()
	if _, ok := th.reserve(ip, user); !ok {
		t.Fatalf("attempt from %s for %q refused", ip, user)
	}
}

func TestThrottleWindow(t *testing.T) {
	th, now := testThrottle()
	for range th.ipMax {
		fail(t, th, "1.2.3.4", "admin")
	}
	if _, ok := th.reserve("1.2.3.4", "someone"); ok {
		t.Error("allowed after max failures")
	}
	if _, ok := th.reserve("5.6.7.8", "admin"); !ok {
		t.Error("another address must not be throttled")
	}
	*now = now.Add(th.window + time.Second)
	if _, ok := th.reserve("1.2.3.4", "admin"); !ok {
		t.Error("failures must expire after the window")
	}
}

func TestThrottleSuccessClearsOnlyItsOwnUsername(t *testing.T) {
	th, _ := testThrottle()
	for range th.ipMax - 1 {
		fail(t, th, "1.2.3.4", "admin")
	}
	own, ok := th.reserve("1.2.3.4", "mallory")
	if !ok {
		t.Fatal("refused")
	}
	own.succeed()
	fail(t, th, "1.2.3.4", "admin")
	if _, ok := th.reserve("1.2.3.4", "admin"); ok {
		t.Error("signing in to one's own account cleared the failures against another")
	}

	th, _ = testThrottle()
	for range th.ipMax - 1 {
		fail(t, th, "1.2.3.4", "ada")
	}
	a, _ := th.reserve("1.2.3.4", "ADA ")
	a.succeed()
	for range th.ipMax {
		fail(t, th, "1.2.3.4", "ada")
	}
}

func TestThrottleReleaseDoesNotCount(t *testing.T) {
	th, _ := testThrottle()
	for range 3 * th.ipMax {
		a, ok := th.reserve("1.2.3.4", "ada")
		if !ok {
			t.Fatal("released attempts were counted")
		}
		a.release()
	}
}

// Parallel attempts are reserved before the password is checked, so no
// more than the limit get through at once.
func TestThrottleIsAtomic(t *testing.T) {
	th, _ := testThrottle()
	var got atomic.Int32
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() {
			if _, ok := th.reserve("1.2.3.4", "admin"); ok {
				got.Add(1)
			}
		})
	}
	wg.Wait()
	if got.Load() != int32(th.ipMax) {
		t.Errorf("%d attempts got through, want %d", got.Load(), th.ipMax)
	}
}

func TestThrottlePerUsername(t *testing.T) {
	th, now := testThrottle()
	home, _ := th.reserve("10.0.0.1", "admin")
	home.succeed()
	for i := range th.userMax {
		fail(t, th, netip.AddrFrom4([4]byte{198, 51, 100, byte(i)}).String(), "admin")
	}
	if _, ok := th.reserve("203.0.113.9", "admin"); ok {
		t.Error("a distributed guesser is not slowed down")
	}
	if _, ok := th.reserve("203.0.113.9", "ada"); !ok {
		t.Error("other usernames must not be affected")
	}
	if _, ok := th.reserve("10.0.0.1", "admin"); !ok {
		t.Error("the owner is locked out where they signed in before")
	}
	*now = now.Add(th.window + time.Second)
	if _, ok := th.reserve("203.0.113.9", "admin"); !ok {
		t.Error("the block on the username must end with the window")
	}
}

func TestThrottleBucketsIPv6By64(t *testing.T) {
	th, _ := testThrottle()
	for i := range th.ipMax {
		fail(t, th, netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, 0, 1, 0, 2, 15: byte(i + 1)}).String(), "")
	}
	if _, ok := th.reserve("2001:db8:1:2:ffff::1", ""); ok {
		t.Error("another address in the same /64 is not throttled")
	}
	if _, ok := th.reserve("2001:db8:1:3::1", ""); !ok {
		t.Error("the next /64 must not be throttled")
	}
}

func TestThrottlePrunes(t *testing.T) {
	th, now := testThrottle()
	for i := range 50 {
		fail(t, th, netip.AddrFrom4([4]byte{192, 0, 2, byte(i)}).String(), fmt.Sprintf("user%d", i))
	}
	*now = now.Add(th.window + 2*time.Minute)
	fail(t, th, "203.0.113.1", "")
	if len(th.byIP) != 1 || len(th.byUser) != 0 {
		t.Errorf("after pruning: %d addresses, %d usernames", len(th.byIP), len(th.byUser))
	}
}

func TestClientIP(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("fd00::/8")}
	tests := []struct {
		name    string
		trusted []netip.Prefix
		remote  string
		xff     []string
		want    string
	}{
		{name: "no proxy", remote: "192.0.2.1:5000", xff: []string{"203.0.113.7"}, want: "192.0.2.1"},
		{name: "untrusted peer", trusted: proxies, remote: "192.0.2.1:5000", xff: []string{"203.0.113.7"}, want: "192.0.2.1"},
		{name: "trusted proxy", trusted: proxies, remote: "10.0.0.2:5000", xff: []string{"203.0.113.7"}, want: "203.0.113.7"},
		{name: "spoofed left hops", trusted: proxies, remote: "10.0.0.2:5000", xff: []string{"1.1.1.1, 203.0.113.7"}, want: "203.0.113.7"},
		{name: "proxy chain", trusted: proxies, remote: "10.0.0.2:5000", xff: []string{"1.1.1.1, 203.0.113.7", "10.1.1.1"}, want: "203.0.113.7"},
		{name: "garbage hop", trusted: proxies, remote: "10.0.0.2:5000", xff: []string{"203.0.113.7, nonsense"}, want: "10.0.0.2"},
		{name: "no header", trusted: proxies, remote: "10.0.0.2:5000", want: "10.0.0.2"},
		{name: "ipv6 and port", trusted: proxies, remote: "[fd00::1]:5000", xff: []string{"[2001:db8::7]:4711"}, want: "2001:db8::7"},
		{name: "mapped peer", trusted: proxies, remote: "[::ffff:10.0.0.2]:5000", xff: []string{"203.0.113.7"}, want: "203.0.113.7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Server{TrustedProxies: tt.trusted}
			r := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
			r.RemoteAddr = tt.remote
			for _, v := range tt.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := s.clientIP(r); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoginThrottleBehindTrustedProxy(t *testing.T) {
	ts := newServer(t, builtFrontend)
	loggedIn(t, ts)
	testServers[ts].TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	c := newClient(t, ts)
	bad := map[string]string{"username": "admin", "password": "nope nope nope"}
	for range 10 {
		if status, _ := c.do("POST", "/api/auth/login", bad, "X-Forwarded-For", "203.0.113.7"); status != http.StatusUnauthorized {
			t.Fatalf("status %d", status)
		}
	}
	if status, _ := c.do("POST", "/api/auth/login", bad, "X-Forwarded-For", "203.0.113.7"); status != http.StatusTooManyRequests {
		t.Errorf("the guessing client: %d, want 429", status)
	}
	good := map[string]string{"username": "admin", "password": testPassword}
	if status, _ := c.do("POST", "/api/auth/login", good, "X-Forwarded-For", "198.51.100.1"); status != http.StatusNoContent {
		t.Errorf("another client behind the same proxy: %d, want 204", status)
	}
}

func TestLoginSuccessDoesNotResetOthersFailures(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	own := generatedPassword(t)
	admin.call("POST", "/api/users", map[string]any{"username": "mallory", "password": own}, http.StatusCreated, nil)
	c := newClient(t, ts)
	for i := range 20 {
		status, _ := c.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "guess guess guess"})
		if i < 10 && status != http.StatusUnauthorized || i >= 10 && status != http.StatusTooManyRequests {
			t.Fatalf("guess %d: status %d", i, status)
		}
		if i == 5 {
			c.call("POST", "/api/auth/login", map[string]string{"username": "mallory", "password": own}, http.StatusNoContent, nil)
		}
	}
}

func TestParallelLoginsAreThrottled(t *testing.T) {
	ts := newServer(t, builtFrontend)
	loggedIn(t, ts)
	var unauthorized, throttled atomic.Int32
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() {
			status, _ := newClient(t, ts).do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "guess guess guess"})
			switch status {
			case http.StatusUnauthorized:
				unauthorized.Add(1)
			case http.StatusTooManyRequests:
				throttled.Add(1)
			}
		})
	}
	wg.Wait()
	if unauthorized.Load() != 10 || throttled.Load() != 190 {
		t.Errorf("%d password checks, %d throttled; want 10 and 190", unauthorized.Load(), throttled.Load())
	}
}
