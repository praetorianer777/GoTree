package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/store"
)

// requireAdmin lets only instance administrators through.
func requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionFrom(r.Context()).User.Role != store.UserRoleAdmin {
			writeError(w, http.StatusForbidden, "only administrators can manage users")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// userRoutes are the instance administrators' account management.
func (s *Server) userRoutes(r chi.Router) {
	r.Get("/users", s.listUsers)
	r.Post("/users", s.createUser)
	r.Get("/users/{id}", s.getUser)
	r.Patch("/users/{id}", s.updateUser)
	r.Delete("/users/{id}", s.deleteUser)
	r.Post("/users/{id}/password", s.resetUserPassword)
	r.Get("/users/{id}/tokens", s.listServiceTokens)
	r.Post("/users/{id}/tokens", s.createServiceToken)
	r.Delete("/users/{id}/tokens/{tokenID}", s.revokeServiceToken)
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListUsers(r.Context())
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		u, err := s.Store.GetUser(r.Context(), id)
		s.respond(w, http.StatusOK, u, err)
	}
}

// newUser creates an account; creating an administrator also takes the
// password of the admin who does it.
type newUser struct {
	store.NewUserInput
	CurrentPassword string `json:"currentPassword"`
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in newUser
	if !decode(w, r, &in) {
		return
	}
	if in.Role == store.UserRoleAdmin && !s.confirmPassword(w, r, in.CurrentPassword) {
		return
	}
	out, err := s.Store.CreateUser(r.Context(), actorFrom(r), in.NewUserInput)
	if err == nil {
		s.Log.Info("user created", "by", sessionFrom(r.Context()).User.Username, "user", out.User.Username, "kind", out.User.Kind)
	}
	s.respond(w, http.StatusCreated, out, err)
}

// userPatch changes an account; making it an administrator also takes the
// password of the admin who does it.
type userPatch struct {
	store.UserPatch
	CurrentPassword string `json:"currentPassword"`
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var p userPatch
	if !decode(w, r, &p) {
		return
	}
	if p.Role != nil && *p.Role == store.UserRoleAdmin {
		before, err := s.Store.GetUser(r.Context(), id)
		if err != nil {
			writeStoreError(w, s.Log, err)
			return
		}
		if before.Role != store.UserRoleAdmin && !s.confirmPassword(w, r, p.CurrentPassword) {
			return
		}
	}
	u, err := s.Store.UpdateUser(r.Context(), actorFrom(r), id, p.UserPatch)
	s.respond(w, http.StatusOK, u, err)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		err := s.Store.DeleteUser(r.Context(), actorFrom(r), id)
		if err == nil {
			s.Log.Info("user deleted", "by", sessionFrom(r.Context()).User.Username, "id", id)
		}
		s.noContent(w, err)
	}
}

func (s *Server) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.ResetInput
	if !decode(w, r, &in) {
		return
	}
	out, err := s.Store.ResetUserPassword(r.Context(), actorFrom(r), id, in)
	if err == nil {
		s.Log.Info("password reset", "by", sessionFrom(r.Context()).User.Username, "user", id, "revokedTokens", out.RevokedTokens)
	}
	s.respond(w, http.StatusOK, out, err)
}

func (s *Server) listServiceTokens(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		if _, err := s.Store.GetUser(r.Context(), id); err != nil {
			writeStoreError(w, s.Log, err)
			return
		}
		list, err := s.Store.ListServiceTokens(r.Context(), id)
		s.respond(w, http.StatusOK, list, err)
	}
}

// newServiceToken is a service account's token request with the admin's
// password, for the same reason as newAPIToken.
type newServiceToken struct {
	store.ServiceTokenInput
	CurrentPassword string `json:"currentPassword"`
}

func (s *Server) createServiceToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in newServiceToken
	if !decode(w, r, &in) {
		return
	}
	if !s.confirmPassword(w, r, in.CurrentPassword) {
		return
	}
	t, err := s.Store.CreateServiceToken(r.Context(), actorFrom(r), id, in.ServiceTokenInput)
	if err == nil {
		s.Log.Info("service token created", "by", sessionFrom(r.Context()).User.Username, "account", id, "token", t.Name, "scopes", t.Scopes.String(), "private", t.Private)
	}
	s.respond(w, http.StatusCreated, t, err)
}

func (s *Server) revokeServiceToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if tokenID, ok := pathID(w, r, "tokenID"); ok {
		s.noContent(w, s.Store.RevokeServiceToken(r.Context(), actorFrom(r), id, tokenID))
	}
}

// accountRoutes let every user manage their own account.
func (s *Server) accountRoutes(r chi.Router) {
	r.Get("/account", s.getAccount)
	r.Patch("/account", s.updateAccount)
	r.Post("/account/password", s.changePassword)
	r.Post("/account/sign-out-others", s.signOutOthers)
	r.Post("/account/revoke-tokens", s.revokeOwnTokens)
}

// sessionToken is the cookie of the current request; account routes run
// behind requireBrowserSession, so there always is one.
func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	acc, err := s.Store.GetAccount(r.Context(), sessionFrom(r.Context()).User.ID, sessionToken(r))
	s.respond(w, http.StatusOK, acc, err)
}

type accountInput struct {
	DisplayName string `json:"displayName"`
}

func (s *Server) updateAccount(w http.ResponseWriter, r *http.Request) {
	var in accountInput
	if !decode(w, r, &in) {
		return
	}
	if err := s.Store.UpdateAccount(r.Context(), actorFrom(r), in.DisplayName); err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	s.getAccount(w, r)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in store.PasswordChange
	if !decode(w, r, &in) {
		return
	}
	user := sessionFrom(r.Context()).User
	// Guessing the current password from a stolen session is a login
	// attempt like any other.
	try, ok := s.throttle.reserve(s.clientIP(r), user.Username)
	if !ok {
		tooManyAttempts(w)
		return
	}
	err := s.Store.ChangePassword(r.Context(), actorFrom(r), sessionToken(r), in)
	var ve *store.ValidationError
	switch {
	case errors.As(err, &ve) && ve.Fields["currentPassword"] != "":
	case err == nil:
		try.succeed()
		s.Log.Info("password changed", "user", user.Username)
	default:
		try.release()
	}
	s.noContent(w, err)
}

type signedOut struct {
	SignedOut int64 `json:"signedOut"`
}

func (s *Server) signOutOthers(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.SignOutOtherSessions(r.Context(), sessionFrom(r.Context()).User.ID, sessionToken(r))
	s.respond(w, http.StatusOK, signedOut{SignedOut: n}, err)
}

type revokedTokens struct {
	Revoked int `json:"revoked"`
}

func (s *Server) revokeOwnTokens(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.RevokeOwnTokens(r.Context(), actorFrom(r))
	if err == nil {
		s.Log.Info("API tokens revoked", "user", sessionFrom(r.Context()).User.Username, "count", n)
	}
	s.respond(w, http.StatusOK, revokedTokens{Revoked: n}, err)
}

func (s *Server) accountLink(w http.ResponseWriter, r *http.Request) {
	try, ok := s.throttle.reserve(s.clientIP(r), "")
	if !ok {
		tooManyAttempts(w)
		return
	}
	info, err := s.Store.AccountLinkInfo(r.Context(), chi.URLParam(r, "token"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "this link is invalid, used or expired")
		return
	}
	try.release()
	s.respond(w, http.StatusOK, info, err)
}

type linkPassword struct {
	Password string `json:"password"`
}

// useAccountLink sets the password chosen through an invitation or reset
// link and signs the user in.
func (s *Server) useAccountLink(w http.ResponseWriter, r *http.Request) {
	var in linkPassword
	if !decode(w, r, &in) {
		return
	}
	try, ok := s.throttle.reserve(s.clientIP(r), "")
	if !ok {
		tooManyAttempts(w)
		return
	}
	u, err := s.Store.UseAccountLink(r.Context(), chi.URLParam(r, "token"), in.Password)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "this link is invalid, used or expired")
		return
	}
	try.release()
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	s.Log.Info("password chosen through a link", "user", u.Username)
	if s.startSession(w, r, u.ID) {
		s.authState(w, r)
	}
}

// memberRoutes manage who belongs to a tree, for its owners and for
// instance administrators.
func (s *Server) memberRoutes(r chi.Router) {
	r.Get("/trees/{treeID}/members", s.listMembers)
	r.Post("/trees/{treeID}/members", s.addMember)
	r.Patch("/trees/{treeID}/members/{userID}", s.setMemberRole)
	r.Delete("/trees/{treeID}/members/{userID}", s.removeMember)
}

// managedTree returns the tree of the path if the user may manage its
// members. Trees the user does not belong to are not found, unless they
// are an administrator.
func (s *Server) managedTree(w http.ResponseWriter, r *http.Request) (int64, bool) {
	treeID, ok := pathID(w, r, "treeID")
	if !ok {
		return 0, false
	}
	user := sessionFrom(r.Context()).User
	role, err := s.Store.TreeRoleOf(r.Context(), treeID, user.ID)
	switch {
	case err != nil:
		writeStoreError(w, s.Log, err)
		return 0, false
	case role == store.RoleOwner || user.Role == store.UserRoleAdmin:
		return treeID, true
	case role == "":
		writeError(w, http.StatusNotFound, "not found")
		return 0, false
	default:
		writeError(w, http.StatusForbidden, store.ErrOwnerOnly.Error())
		return 0, false
	}
}

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request) {
	if treeID, ok := s.managedTree(w, r); ok {
		list, err := s.Store.ListMembers(r.Context(), treeID)
		s.respond(w, http.StatusOK, list, err)
	}
}

func (s *Server) addMember(w http.ResponseWriter, r *http.Request) {
	treeID, ok := s.managedTree(w, r)
	if !ok {
		return
	}
	var in store.MemberInput
	if !decode(w, r, &in) {
		return
	}
	m, err := s.Store.AddMember(r.Context(), actorFrom(r), treeID, in)
	s.respond(w, http.StatusCreated, m, err)
}

type memberRole struct {
	Role string `json:"role"`
}

func (s *Server) setMemberRole(w http.ResponseWriter, r *http.Request) {
	treeID, ok := s.managedTree(w, r)
	if !ok {
		return
	}
	userID, ok := pathID(w, r, "userID")
	if !ok {
		return
	}
	var in memberRole
	if !decode(w, r, &in) {
		return
	}
	m, err := s.Store.SetMemberRole(r.Context(), actorFrom(r), treeID, userID, in.Role)
	s.respond(w, http.StatusOK, m, err)
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request) {
	treeID, ok := s.managedTree(w, r)
	if !ok {
		return
	}
	if userID, ok := pathID(w, r, "userID"); ok {
		s.noContent(w, s.Store.RemoveMember(r.Context(), actorFrom(r), treeID, userID))
	}
}
