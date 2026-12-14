package api

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBodyDeadline(t *testing.T) {
	old := bodyGrace
	bodyGrace = 200 * time.Millisecond
	t.Cleanup(func() { bodyGrace = old })

	type result struct {
		n               int
		readErr, ctxErr error
	}
	results := make(chan result, 1)
	ts := httptest.NewServer(bodyDeadline(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err == nil {
			// Busy past the deadline after the body is read, as an import is.
			time.Sleep(3 * bodyGrace)
		}
		results <- result{len(data), err, r.Context().Err()}
	})))
	defer ts.Close()

	send := func(body string, length int) result {
		t.Helper()
		conn, err := net.Dial("tcp", ts.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fmt.Fprintf(conn, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: %d\r\n\r\n%s", length, body)
		go func() { _, _ = http.ReadResponse(bufio.NewReader(conn), nil) }()
		select {
		case res := <-results:
			return res
		case <-time.After(5 * time.Second):
			t.Fatal("the handler is still waiting for the body")
			return result{}
		}
	}

	if res := send("abc", 100); res.readErr == nil {
		t.Errorf("a stalled body was read: %+v", res)
	}
	big := strings.Repeat("x", 256<<10)
	if res := send(big, len(big)); res.readErr != nil || res.n != len(big) || res.ctxErr != nil {
		t.Errorf("a complete body: %+v", res)
	}
}
