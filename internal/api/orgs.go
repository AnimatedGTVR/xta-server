package api

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// GET /api/v1/orgs/{orgID}/users
func (s *Server) handleListOrgUsers(w http.ResponseWriter, r *http.Request) {
	orgID := chi.URLParam(r, "orgID")
	claims := claimsFrom(r)

	// Resolve org (orgID may be name or internal ID)
	org, err := s.db.GetOrgByName(orgID)
	if errors.Is(err, sql.ErrNoRows) {
		org, err = s.db.GetOrg(orgID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "organization not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if org.ID != claims.OrgID {
		writeError(w, http.StatusForbidden, "access denied")
		return
	}

	users, err := s.db.ListUsers(org.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	type userView struct {
		Username string   `json:"username"`
		Email    string   `json:"email"`
		Role     string   `json:"role"`
		Disabled bool     `json:"disabled,omitempty"`
		Groups   []string `json:"groups"`
	}

	out := make([]userView, 0, len(users))
	for _, u := range users {
		groups := []string{"xta-users"}
		switch u.Role {
		case "admin", "owner", "it", "operator":
			groups = append(groups, "wheel")
		}
		out = append(out, userView{
			Username: u.Username,
			Email:    u.Email,
			Role:     u.Role,
			Disabled: u.Disabled,
			Groups:   groups,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}
