package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/AnimatedGTVR/xta-server/internal/token"
	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
)

// POST /api/v1/admin/orgs
// Body: { name, display_name }
func (s *Server) handleAdminCreateOrg(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		DisplayName string `json:"display_name"`
	}
	if err := readJSON(r, &req); err != nil || req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Name
	}
	org, err := s.db.CreateOrg(req.Name, req.DisplayName)
	if err != nil {
		writeError(w, http.StatusConflict, fmt.Sprintf("could not create org: %v", err))
		return
	}
	writeJSON(w, http.StatusCreated, org)
}

// GET /api/v1/admin/orgs
func (s *Server) handleAdminListOrgs(w http.ResponseWriter, r *http.Request) {
	orgs, err := s.db.ListOrgs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orgs": orgs})
}

// POST /api/v1/admin/orgs/{orgID}/users
// Body: { username, email, password, role }
func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	orgID := chi.URLParam(r, "orgID")

	org, err := s.db.GetOrgByName(orgID)
	if errors.Is(err, sql.ErrNoRows) {
		org, err = s.db.GetOrg(orgID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "org not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password are required")
		return
	}
	if req.Email == "" {
		req.Email = req.Username
	}
	if req.Role == "" {
		req.Role = "user"
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not hash password")
		return
	}

	user, err := s.db.CreateUser(org.ID, req.Username, req.Email, string(hash), req.Role)
	if err != nil {
		writeError(w, http.StatusConflict, fmt.Sprintf("could not create user: %v", err))
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":       user.ID,
		"username": user.Username,
		"email":    user.Email,
		"role":     user.Role,
		"org_id":   org.Name,
	})
}

// GET /api/v1/admin/orgs/{orgID}/users
func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	orgID := chi.URLParam(r, "orgID")

	org, err := s.db.GetOrgByName(orgID)
	if errors.Is(err, sql.ErrNoRows) {
		org, err = s.db.GetOrg(orgID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "org not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	users, err := s.db.ListUsers(org.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

// DELETE /api/v1/admin/orgs/{orgID}/users/{userID}
func (s *Server) handleAdminDisableUser(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userID")
	if err := s.db.DisableUser(userID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not disable user")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "disabled"})
}

// PUT /api/v1/admin/orgs/{orgID}/users/{userID}/role
// Body: { role }
func (s *Server) handleAdminSetUserRole(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userID")
	var req struct {
		Role string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil || req.Role == "" {
		writeError(w, http.StatusBadRequest, "role is required")
		return
	}
	if err := s.db.UpdateUserRole(userID, req.Role); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update role")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"role": req.Role})
}

// POST /api/v1/admin/orgs/{orgID}/enrollment-tokens
// Body: { label, single_use, expires_in_seconds }
func (s *Server) handleAdminCreateToken(w http.ResponseWriter, r *http.Request) {
	orgID := chi.URLParam(r, "orgID")

	org, err := s.db.GetOrgByName(orgID)
	if errors.Is(err, sql.ErrNoRows) {
		org, err = s.db.GetOrg(orgID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "org not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	var req struct {
		Label            string `json:"label"`
		SingleUse        *bool  `json:"single_use"`
		ExpiresInSeconds *int64 `json:"expires_in_seconds"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	singleUse := true
	if req.SingleUse != nil {
		singleUse = *req.SingleUse
	}

	var expiresAt *int64
	if req.ExpiresInSeconds != nil && *req.ExpiresInSeconds > 0 {
		t := time.Now().Add(time.Duration(*req.ExpiresInSeconds) * time.Second).Unix()
		expiresAt = &t
	}

	rawToken, err := newRandomToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate token")
		return
	}

	tok, err := s.db.CreateEnrollmentToken(org.ID, rawToken, req.Label, singleUse, expiresAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create token")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         tok.ID,
		"token":      rawToken,
		"label":      tok.Label,
		"single_use": tok.SingleUse,
		"expires_at": tok.ExpiresAt,
		"org_id":     org.Name,
	})
}

// GET /api/v1/admin/orgs/{orgID}/enrollment-tokens
func (s *Server) handleAdminListTokens(w http.ResponseWriter, r *http.Request) {
	orgID := chi.URLParam(r, "orgID")

	org, err := s.db.GetOrgByName(orgID)
	if errors.Is(err, sql.ErrNoRows) {
		org, err = s.db.GetOrg(orgID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "org not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	tokens, err := s.db.ListEnrollmentTokens(org.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": tokens})
}

// PUT /api/v1/admin/orgs/{orgID}/policy
// Body: { policy: { key: value }, revision: "v1" }
func (s *Server) handleAdminSetOrgPolicy(w http.ResponseWriter, r *http.Request) {
	orgID := chi.URLParam(r, "orgID")
	s.upsertPolicy(w, r, orgID, "")
}

// PUT /api/v1/admin/machines/{machineID}/policy
// Body: { policy: { key: value }, revision: "v1" }
func (s *Server) handleAdminSetMachinePolicy(w http.ResponseWriter, r *http.Request) {
	machineID := chi.URLParam(r, "machineID")

	machine, err := s.db.GetMachineByMachineID(machineID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.upsertPolicy(w, r, machine.OrgID, machineID)
}

// GET /api/v1/admin/machines
func (s *Server) handleAdminListMachines(w http.ResponseWriter, r *http.Request) {
	orgID := r.URL.Query().Get("org")
	if orgID == "" {
		writeError(w, http.StatusBadRequest, "org query param required")
		return
	}

	org, err := s.db.GetOrgByName(orgID)
	if errors.Is(err, sql.ErrNoRows) {
		org, err = s.db.GetOrg(orgID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "org not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	machines, err := s.db.ListMachines(org.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"machines": machines})
}

func (s *Server) upsertPolicy(w http.ResponseWriter, r *http.Request, orgID, machineID string) {
	var req struct {
		Policy   json.RawMessage `json:"policy"`
		Revision string          `json:"revision"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	policyStr := "{}"
	if req.Policy != nil {
		policyStr = string(req.Policy)
	}
	revision := req.Revision
	if revision == "" {
		revision = fmt.Sprintf("%d", time.Now().Unix())
	}

	if err := s.db.UpsertPolicy(orgID, machineID, policyStr, revision); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save policy")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"revision": revision, "status": "ok"})
}

func newRandomToken() (string, error) {
	return token.NewRandom(32)
}
