package api

import (
	"io"
	"net/http"
	"time"
)

// A request body may take bodyGrace plus one second for every
// bodyMinRate bytes it has sent. A client that sends nothing, or trickles
// a byte now and then to hold the connection, is cut off; an upload of
// any size that keeps moving is not, which a fixed ReadTimeout would do.
var bodyGrace = time.Minute

const bodyMinRate = 1 << 10

// bodyDeadline sets a read deadline that moves with the progress of the
// request body. net/http clears it once the body is read, so a handler
// still busy afterwards, such as an import, keeps its context; a
// server-wide ReadTimeout would cancel it.
func bodyDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			b := &deadlineBody{ReadCloser: r.Body, rc: http.NewResponseController(w), start: time.Now()}
			b.extend()
			r.Body = b
		}
		next.ServeHTTP(w, r)
	})
}

type deadlineBody struct {
	io.ReadCloser
	rc    *http.ResponseController
	start time.Time
	n     int64
	done  bool
}

func (b *deadlineBody) extend() {
	allowed := bodyGrace + time.Duration(b.n/bodyMinRate)*time.Second
	if b.rc.SetReadDeadline(b.start.Add(allowed)) != nil {
		b.done = true
	}
}

func (b *deadlineBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n += int64(n)
	if err != nil {
		b.done = true
	}
	if !b.done {
		b.extend()
	}
	return n, err
}
