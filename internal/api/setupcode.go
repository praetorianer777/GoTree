package api

import (
	"crypto/rand"
	"crypto/subtle"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

const setupCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// NewSetupCode returns a random one-time code for the setup screen, such as
// "K7QM-2XRD". The server prints it to its log, so only someone who can
// read the log can claim a fresh instance from another machine.
func NewSetupCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	out := make([]byte, 0, 9)
	for i, c := range b {
		if i == 4 {
			out = append(out, '-')
		}
		out = append(out, setupCodeAlphabet[int(c)%len(setupCodeAlphabet)])
	}
	return string(out)
}

func normalizeSetupCode(code string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '-' || r == ' ':
			return -1
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		}
		return r
	}, code)
}

func (s *Server) setupCodeMatches(code string) bool {
	want := normalizeSetupCode(s.SetupCode)
	got := normalizeSetupCode(code)
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// localRequest reports whether r comes straight from this machine. A
// request through a reverse proxy carries a forwarding header and does not
// count, even when the proxy itself connects over loopback; nor does one
// from a container's published port, which arrives from the bridge.
func localRequest(r *http.Request) bool {
	for _, h := range []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Unmap().IsLoopback()
}
