package api

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/AnimatedGTVR/xta-server/internal/token"
	"golang.org/x/crypto/bcrypt"
)

// POST /api/v1/auth/login
// Body: { username, password, machine_id }
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		MachineID string `json:"machine_id"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password are required")
		return
	}

	// Find the machine to look up the org
	machine, err := s.db.GetMachineByMachineID(req.MachineID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	var orgID string
	if machine != nil {
		orgID = machine.OrgID
	}

	// Look up user by username or email within the org
	user, err := s.db.GetUserByUsername(orgID, req.Username)
	if errors.Is(err, sql.ErrNoRows) {
		user, err = s.db.GetUserByEmail(orgID, req.Username)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if user.Disabled {
		writeError(w, http.StatusUnauthorized, "account is disabled")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	machineIDForToken := req.MachineID
	if machine == nil {
		machineIDForToken = ""
	}

	signed, _, err := token.Issue(s.cfg.JWTSecret, user.ID, user.OrgID, user.Username, user.Role, machineIDForToken, s.cfg.TokenTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue token")
		return
	}

	rawRefresh, err := token.NewRandom(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue refresh token")
		return
	}
	expiresAt := time.Now().Add(s.cfg.RefreshTTL).Unix()
	if err := s.db.CreateRefreshToken(user.ID, machineIDForToken, rawRefresh, expiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store refresh token")
		return
	}

	exp := time.Now().Add(s.cfg.TokenTTL)
	writeJSON(w, http.StatusOK, map[string]any{
		"token":         signed,
		"refresh_token": rawRefresh,
		"user":          user.Username,
		"email":         user.Email,
		"role":          user.Role,
		"expires":       exp.UTC().Format(time.RFC3339),
		"expires_in":    int64(s.cfg.TokenTTL.Seconds()),
	})
}

// POST /api/v1/auth/refresh
// Body: { refresh_token, machine_id }
func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
		MachineID    string `json:"machine_id"`
	}
	if err := readJSON(r, &req); err != nil || req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "refresh_token is required")
		return
	}

	rt, err := s.db.ConsumeRefreshToken(req.RefreshToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or already-used refresh token")
		return
	}

	if time.Now().Unix() > rt.ExpiresAt {
		writeError(w, http.StatusUnauthorized, "refresh token expired")
		return
	}

	user, err := s.db.GetUser(rt.UserID)
	if err != nil || user.Disabled {
		writeError(w, http.StatusUnauthorized, "account unavailable")
		return
	}

	signed, _, err := token.Issue(s.cfg.JWTSecret, user.ID, user.OrgID, user.Username, user.Role, rt.MachineID, s.cfg.TokenTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue token")
		return
	}

	newRefresh, err := token.NewRandom(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue refresh token")
		return
	}
	newExp := time.Now().Add(s.cfg.RefreshTTL).Unix()
	if err := s.db.CreateRefreshToken(user.ID, rt.MachineID, newRefresh, newExp); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store refresh token")
		return
	}

	exp := time.Now().Add(s.cfg.TokenTTL)
	writeJSON(w, http.StatusOK, map[string]any{
		"token":         signed,
		"refresh_token": newRefresh,
		"user":          user.Username,
		"email":         user.Email,
		"role":          user.Role,
		"expires":       exp.UTC().Format(time.RFC3339),
		"expires_in":    int64(s.cfg.TokenTTL.Seconds()),
	})
}
