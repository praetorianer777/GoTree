package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/praetorianer777/gotree/internal/store"
)

const sessionCookie = "gotree_session"

type ctxKey int

const sessionKey ctxKey = 0

func sessionFrom(ctx context.Context) store.Session {
	s, _ := ctx.Value(sessionKey).(store.Session)
	return s
}

func actorFrom(r *http.Request) store.Actor {
	return sessionFrom(r.Context()).Actor()
}

type treeInfo struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type authState struct {
	SetupRequired bool `json:"setupRequired"`
	// SetupCodeRequired is set while setup is required and the request does
	// not come from the server's own machine; the setup screen then asks
	// for the code from the server log.
	SetupCodeRequired bool        `json:"setupCodeRequired"`
	User              *store.User `json:"user"`
	Tree              *treeInfo   `json:"tree"`
	// PasswordChangeRequired is set while the user signs in with a password
	// an administrator chose; the app asks for a new one first.
	PasswordChangeRequired bool `json:"passwordChangeRequired"`
}

func (s *Server) authState(w http.ResponseWriter, r *http.Request) {
	need, err := s.Store.NeedsSetup(r.Context())
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	state := authState{SetupRequired: need, SetupCodeRequired: need && !localRequest(r)}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if sess, err := s.Store.SessionByToken(r.Context(), c.Value); err == nil {
			state.User = &sess.User
			state.PasswordChangeRequired = sess.MustChangePassword
			if sess.TreeID != 0 {
				name, err := s.Store.TreeName(r.Context(), sess.TreeID)
				if err != nil {
					writeStoreError(w, s.Log, err)
					return
				}
				state.Tree = &treeInfo{ID: sess.TreeID, Name: name, Role: sess.TreeRole}
			}
		}
	}
	writeJSON(w, http.StatusOK, state)
}

type setupInput struct {
	store.SetupInput
	// SetupCode is the code from the server log, needed unless the request
	// comes from the server's own machine.
	SetupCode string `json:"setupCode"`
}

// setup creates the first account. Until it exists anyone who reaches the
// server could claim it, so a request from another machine also needs the
// code the server printed to its log, and attempts share the login
// throttle.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in setupInput
	if !decode(w, r, &in) {
		return
	}
	ip := s.clientIP(r)
	try, ok := s.throttle.reserve(ip, "")
	if !ok {
		tooManyAttempts(w)
		return
	}
	if !localRequest(r) && !s.setupCodeMatches(in.SetupCode) {
		s.Log.Warn("setup with a wrong setup code", "ip", ip)
		writeJSON(w, http.StatusForbidden, errorBody{
			Error:  "the setup code is missing or wrong; the server prints it to its log",
			Fields: map[string]string{"setupCode": "is missing or wrong"},
			Code:   codeSetupCode,
		})
		return
	}
	u, err := s.Store.Setup(r.Context(), in.SetupInput)
	if errors.Is(err, store.ErrSetupDone) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		try.release()
		writeStoreError(w, s.Log, err)
		return
	}
	try.release()
	if !s.startSession(w, r, u.ID) {
		return
	}
	s.Log.Info("setup completed", "user", u.Username)
	s.authState(w, r)
}

type loginInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in loginInput
	if !decode(w, r, &in) {
		return
	}
	ip := s.clientIP(r)
	try, ok := s.throttle.reserve(ip, in.Username)
	if !ok {
		tooManyAttempts(w)
		return
	}
	u, err := s.Store.Authenticate(r.Context(), in.Username, in.Password)
	switch {
	case errors.Is(err, store.ErrBadCredentials):
		s.Log.Warn("failed login", s.attemptedUser(r.Context(), in.Username), "ip", ip)
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	case errors.Is(err, store.ErrAccountDisabled):
		try.release()
		s.Log.Warn("login to a disabled account", "user", in.Username, "ip", ip)
		writeError(w, http.StatusForbidden, err.Error())
		return
	case errors.Is(err, store.ErrPasswordExpired):
		try.release()
		s.Log.Warn("login with an expired temporary password", "user", in.Username, "ip", ip)
		writeJSON(w, http.StatusUnauthorized, errorBody{Error: err.Error(), Code: codePasswordExpired})
		return
	case err != nil:
		try.release()
		writeStoreError(w, s.Log, err)
		return
	}
	try.succeed()
	if s.startSession(w, r, u.ID) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// unknownUserKey keys the fingerprints of unknown usernames in the log. It
// is random per process so the log cannot be searched for guessed names,
// yet repeated attempts with one name still look alike.
var unknownUserKey = func() []byte {
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		panic(err)
	}
	return k
}()

// attemptedUser is how a failed login names its username in the log: as
// typed if it is an account, otherwise only as a fingerprint, because
// people type their password into the username field.
func (s *Server) attemptedUser(ctx context.Context, username string) slog.Attr {
	if u, err := s.Store.UserByUsername(ctx, username); err == nil {
		return slog.String("user", u.Username)
	}
	mac := hmac.New(sha256.New, unknownUserKey)
	mac.Write([]byte(username))
	return slog.String("unknownUser", hex.EncodeToString(mac.Sum(nil))[:12])
}

func tooManyAttempts(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "900")
	writeError(w, http.StatusTooManyRequests, "too many failed logins, try again later")
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := s.Store.DeleteSession(r.Context(), c.Value); err != nil {
			writeStoreError(w, s.Log, err)
			return
		}
	}
	http.SetCookie(w, s.cookie(r, "", -1))
	// Media is revalidated before every use anyway (privateMediaCache);
	// this also drops the copies themselves where the browser honours it,
	// which is only in a secure context.
	w.Header().Set("Clear-Site-Data", `"cache"`)
	w.WriteHeader(http.StatusNoContent)
}

// startSession creates a session and sets its cookie. The new cookie is
// also put on the request, so a handler can answer with the logged-in state
// right away.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, userID int64) bool {
	token, err := s.Store.CreateSession(r.Context(), userID, r.UserAgent())
	if err != nil {
		writeStoreError(w, s.Log, err)
		return false
	}
	c := s.cookie(r, token, int(store.SessionTTL/time.Second))
	http.SetCookie(w, c)
	r.Header.Del("Cookie")
	r.AddCookie(c)
	return true
}

func (s *Server) cookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		// Behind a TLS-terminating proxy the request itself is plain HTTP;
		// the header only ever makes the cookie stricter.
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	}
}

// requireSession rejects requests without a valid session in a tree.
func (s *Server) requireSession(next http.Handler) http.Handler {
	return s.authenticate(requireTree(next))
}

// requireTree rejects sessions of users who belong to no tree.
func requireTree(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionFrom(r.Context()).TreeID == 0 {
			writeError(w, http.StatusForbidden, "you are not a member of any tree")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// authenticate rejects requests without a valid session, with or without a
// tree. A bearer token stands in for the cookie; failed tokens count
// against the client address like failed logins.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var sess store.Session
		var err error
		if token, ok := bearerToken(r); ok {
			ip := s.clientIP(r)
			try, ok := s.tokenThrottle.reserve(ip, "")
			if !ok {
				w.Header().Set("Retry-After", "900")
				writeError(w, http.StatusTooManyRequests, "too many failed token attempts, try again later")
				return
			}
			sess, err = s.Store.SessionByAPIToken(r.Context(), token)
			if errors.Is(err, store.ErrNotFound) {
				s.Log.Warn("failed API token", "ip", ip)
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				writeError(w, http.StatusUnauthorized, "invalid, expired or revoked API token")
				return
			}
			try.release()
		} else {
			c, cerr := r.Cookie(sessionCookie)
			if cerr != nil {
				writeError(w, http.StatusUnauthorized, "not logged in")
				return
			}
			sess, err = s.Store.SessionByToken(r.Context(), c.Value)
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusUnauthorized, "not logged in")
				return
			}
		}
		if err != nil {
			writeStoreError(w, s.Log, err)
			return
		}
		if sess.MustChangePassword && !passwordChangeAllows(r) {
			writeJSON(w, http.StatusForbidden, errorBody{Error: "choose a new password first", Code: codePasswordChange})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey, sess)))
	})
}

// codePasswordChange marks the error for a user who signed in with a
// temporary password; the app then asks for a new one.
const codePasswordChange = "password_change_required"

// codeSetupCode marks a setup from another machine without the right
// setup code.
const codeSetupCode = "setup_code"

// codePasswordExpired marks a login with the right temporary password after
// it expired.
const codePasswordExpired = "password_expired"

// passwordChangeAllows lists what a user may do before replacing a
// temporary password: read and name their account and change the password.
// The /api/auth routes do not pass through authenticate at all.
func passwordChangeAllows(r *http.Request) bool {
	switch r.URL.Path {
	case "/api/account":
		return r.Method == http.MethodGet || r.Method == http.MethodPatch
	case "/api/account/password":
		return r.Method == http.MethodPost
	}
	return false
}

// requireBrowserSession refuses API tokens, so a leaked token can neither
// mint more of them nor download the instance backup.
func requireBrowserSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionFrom(r.Context()).TokenID != 0 {
			writeError(w, http.StatusForbidden, "API tokens cannot do this; sign in")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// bearerToken returns the token of an "Authorization: Bearer" header.
func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	return strings.TrimSpace(token), true
}

// skipCSRFForBearer applies the cross-origin check to cookie requests only.
// A bearer request carries no ambient credential a foreign page could ride
// on, and browsers cannot add the header cross-origin without a CORS
// preflight, which this server never grants.
func skipCSRFForBearer(protect func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		protected := protect(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := bearerToken(r); ok {
				next.ServeHTTP(w, r)
				return
			}
			protected.ServeHTTP(w, r)
		})
	}
}

// requireEditor lets viewers read but not change anything. API tokens are
// checked by the scopes each route declares instead (see access); their
// write scopes only work while their user may edit.
func requireEditor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if sessionFrom(r.Context()).TokenID == 0 && !actorFrom(r).CanEdit() {
				writeError(w, http.StatusForbidden, "you can only view this tree")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
