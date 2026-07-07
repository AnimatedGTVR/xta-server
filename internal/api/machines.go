package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

// POST /api/v1/machines/enroll
// Body: { org_id, enroll_token, machine_id, hostname, os }
func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrgID       string `json:"org_id"`
		EnrollToken string `json:"enroll_token"`
		MachineID   string `json:"machine_id"`
		Hostname    string `json:"hostname"`
		OS          string `json:"os"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.OrgID == "" || req.EnrollToken == "" || req.MachineID == "" {
		writeError(w, http.StatusBadRequest, "org_id, enroll_token, and machine_id are required")
		return
	}

	org, err := s.db.GetOrgByName(req.OrgID)
	if errors.Is(err, sql.ErrNoRows) {
		// Also try by ID
		org, err = s.db.GetOrg(req.OrgID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "organization not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	tok, err := s.db.GetEnrollmentTokenByRaw(req.EnrollToken)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid enrollment token")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if tok.OrgID != org.ID {
		writeError(w, http.StatusUnauthorized, "token does not belong to this organization")
		return
	}
	if tok.Used && tok.SingleUse {
		writeError(w, http.StatusUnauthorized, "enrollment token has already been used")
		return
	}
	if tok.ExpiresAt != nil && time.Now().Unix() > *tok.ExpiresAt {
		writeError(w, http.StatusUnauthorized, "enrollment token has expired")
		return
	}

	// Check if machine already enrolled — allow re-enrollment
	existing, err := s.db.GetMachineByMachineID(req.MachineID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if existing != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"enrolled":   true,
			"machine_id": existing.MachineID,
			"org_id":     org.Name,
			"org_name":   org.DisplayName,
		})
		return
	}

	hostname := req.Hostname
	if hostname == "" {
		hostname = req.MachineID
	}
	m, err := s.db.CreateMachine(org.ID, req.MachineID, hostname, req.OS)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not register machine")
		return
	}

	if tok.SingleUse {
		_ = s.db.MarkEnrollmentTokenUsed(tok.ID)
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"enrolled":   true,
		"machine_id": m.MachineID,
		"org_id":     org.Name,
		"org_name":   org.DisplayName,
	})
}

// GET /api/v1/machines/{machineID}/heartbeat
func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	machineID := chi.URLParam(r, "machineID")
	claims := claimsFrom(r)

	if claims.MachineID != "" && claims.MachineID != machineID {
		writeError(w, http.StatusForbidden, "token machine_id does not match path")
		return
	}

	if err := s.db.UpdateHeartbeat(machineID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update heartbeat")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/v1/machines/{machineID}/policy
func (s *Server) handleGetPolicy(w http.ResponseWriter, r *http.Request) {
	machineID := chi.URLParam(r, "machineID")
	claims := claimsFrom(r)

	machine, err := s.db.GetMachineByMachineID(machineID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if machine.OrgID != claims.OrgID {
		writeError(w, http.StatusForbidden, "machine does not belong to your organization")
		return
	}

	// Try machine-specific policy first, then fall back to org-wide policy
	policy, err := s.db.GetPolicy(machine.OrgID, machineID)
	if errors.Is(err, sql.ErrNoRows) {
		policy, err = s.db.GetPolicy(machine.OrgID, "")
	}
	if errors.Is(err, sql.ErrNoRows) {
		// No policy configured — return empty
		writeJSON(w, http.StatusOK, map[string]any{
			"policy":   map[string]any{},
			"revision": "none",
		})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	var policyObj any
	if err := json.Unmarshal([]byte(policy.PolicyJSON), &policyObj); err != nil {
		policyObj = map[string]any{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"policy":   policyObj,
		"revision": policy.Revision,
	})
}
