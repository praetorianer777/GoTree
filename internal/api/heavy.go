package api

import "net/http"

// startHeavy takes the slot that imports and export checks share. Each of
// them can hold hundreds of megabytes in memory and keep a core busy for
// minutes, so one runs at a time. A request finding the slot taken is
// refused with 503 straight away rather than queued: it has not read its
// upload yet, and the body deadline would run out while it waited.
func (s *Server) startHeavy(w http.ResponseWriter) (release func(), ok bool) {
	select {
	case s.heavy <- struct{}{}:
		return func() { <-s.heavy }, true
	default:
		w.Header().Set("Retry-After", "30")
		writeError(w, http.StatusServiceUnavailable, "another import or export check is running; try again in a moment")
		return nil, false
	}
}
