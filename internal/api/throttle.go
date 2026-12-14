package api

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// clientIP is the address failed logins are counted against: the TCP peer,
// or, when the peer is a trusted proxy, the right-most address in
// X-Forwarded-For that is not a trusted proxy itself. Everything left of
// that hop was written by the client and is ignored, so nobody can dodge
// the throttle by sending the header themselves.
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peer = peer.Unmap()
	if !s.trusted(peer) {
		return peer.String()
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	client := peer
	for i := len(hops) - 1; i >= 0; i-- {
		addr, ok := parseHop(hops[i])
		if !ok {
			break
		}
		client = addr
		if !s.trusted(addr) {
			break
		}
	}
	return client.String()
}

func (s *Server) trusted(addr netip.Addr) bool {
	for _, p := range s.TrustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// parseHop reads one X-Forwarded-For entry; some proxies add a port.
func parseHop(hop string) (netip.Addr, bool) {
	hop = strings.TrimSpace(hop)
	if addr, err := netip.ParseAddr(hop); err == nil {
		return addr.Unmap(), true
	}
	if ap, err := netip.ParseAddrPort(hop); err == nil {
		return ap.Addr().Unmap(), true
	}
	return netip.Addr{}, false
}

// throttleBucket groups IPv6 clients by /64, the smallest network a
// provider hands out, so one client cannot rotate through its addresses.
func throttleBucket(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Is4() {
		return ip
	}
	p, err := addr.Prefix(64)
	if err != nil {
		return ip
	}
	return p.String()
}

// loginThrottle limits password and token guessing. Failures count against
// the client address and against the username they were for:
//
//   - ipMax failures from one address (IPv6: one /64) within window block
//     every further attempt from there.
//   - userMax failures for one username from all addresses together within
//     window block further attempts for that username, except from
//     addresses where it signed in successfully during the last knownFor.
//     A distributed guesser is slowed down, but cannot lock the account's
//     owner out of the places they normally sign in from.
//
// A successful sign-in clears only the failures for that username from
// that address, so an attacker's own account cannot wipe the failures
// against someone else's.
type loginThrottle struct {
	mu       sync.Mutex
	byIP     map[string][]failure
	byUser   map[string][]failure
	known    map[knownKey]time.Time
	ipMax    int
	userMax  int
	window   time.Duration
	knownFor time.Duration
	now      func() time.Time
	seq      uint64
	pruned   time.Time
}

// failure is a failed or ongoing attempt; other is the username in byIP
// and the address in byUser.
type failure struct {
	at    time.Time
	id    uint64
	other string
}

type knownKey struct{ user, ip string }

func newLoginThrottle() *loginThrottle {
	return &loginThrottle{
		byIP:     map[string][]failure{},
		byUser:   map[string][]failure{},
		known:    map[knownKey]time.Time{},
		ipMax:    10,
		userMax:  30,
		window:   15 * time.Minute,
		knownFor: 30 * 24 * time.Hour,
		now:      time.Now,
	}
}

// attempt is a reserved try. It counts as a failure from the moment it is
// reserved, so parallel requests cannot get more tries than the limit;
// release or succeed take it back.
type attempt struct {
	t        *loginThrottle
	ip, user string
	id       uint64
}

// reserve claims an attempt for user (empty for attempts without one, such
// as account links and API tokens) from ip, or reports false when the
// limit is reached.
func (t *loginThrottle) reserve(ip, user string) (*attempt, bool) {
	ip, user = throttleBucket(ip), normalizeUser(user)
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	t.prune(now)
	if len(t.recent(t.byIP, ip, now)) >= t.ipMax {
		return nil, false
	}
	if user != "" && len(t.recent(t.byUser, user, now)) >= t.userMax {
		if at, ok := t.known[knownKey{user, ip}]; !ok || now.Sub(at) > t.knownFor {
			return nil, false
		}
	}
	t.seq++
	t.byIP[ip] = append(t.byIP[ip], failure{at: now, id: t.seq, other: user})
	if user != "" {
		t.byUser[user] = append(t.byUser[user], failure{at: now, id: t.seq, other: ip})
	}
	return &attempt{t: t, ip: ip, user: user, id: t.seq}, true
}

// release takes back an attempt that neither failed nor succeeded, such as
// a malformed request.
func (a *attempt) release() {
	a.t.mu.Lock()
	defer a.t.mu.Unlock()
	a.t.drop(a.ip, a.user, func(f failure) bool { return f.id == a.id })
}

// succeed takes back the attempt and the earlier failures for the same
// username from the same address, and remembers the address as one the
// user signs in from.
func (a *attempt) succeed() {
	if a.user == "" {
		a.release()
		return
	}
	a.t.mu.Lock()
	defer a.t.mu.Unlock()
	a.t.byIP[a.ip] = without(a.t.byIP[a.ip], func(f failure) bool { return f.id == a.id || f.other == a.user })
	a.t.byUser[a.user] = without(a.t.byUser[a.user], func(f failure) bool { return f.id == a.id || f.other == a.ip })
	a.t.tidy(a.ip, a.user)
	a.t.known[knownKey{a.user, a.ip}] = a.t.now()
}

func (t *loginThrottle) drop(ip, user string, match func(failure) bool) {
	t.byIP[ip] = without(t.byIP[ip], match)
	if user != "" {
		t.byUser[user] = without(t.byUser[user], match)
	}
	t.tidy(ip, user)
}

func (t *loginThrottle) tidy(ip, user string) {
	if len(t.byIP[ip]) == 0 {
		delete(t.byIP, ip)
	}
	if len(t.byUser[user]) == 0 {
		delete(t.byUser, user)
	}
}

func without(list []failure, match func(failure) bool) []failure {
	kept := list[:0]
	for _, f := range list {
		if !match(f) {
			kept = append(kept, f)
		}
	}
	return kept
}

func (t *loginThrottle) recent(m map[string][]failure, key string, now time.Time) []failure {
	cutoff := now.Add(-t.window)
	kept := without(m[key], func(f failure) bool { return !f.at.After(cutoff) })
	if len(kept) == 0 {
		delete(m, key)
		return nil
	}
	m[key] = kept
	return kept
}

// prune forgets expired entries of all clients once a minute, so addresses
// and usernames that never come back do not pile up.
func (t *loginThrottle) prune(now time.Time) {
	if now.Sub(t.pruned) < time.Minute {
		return
	}
	t.pruned = now
	for ip := range t.byIP {
		t.recent(t.byIP, ip, now)
	}
	for user := range t.byUser {
		t.recent(t.byUser, user, now)
	}
	for k, at := range t.known {
		if now.Sub(at) > t.knownFor {
			delete(t.known, k)
		}
	}
}

// normalizeUser matches how usernames are looked up, ignoring case and
// surrounding space; the length cap keeps junk input from growing the map.
func normalizeUser(user string) string {
	user = strings.ToLower(strings.TrimSpace(user))
	if len(user) > 100 {
		user = user[:100]
	}
	return user
}
