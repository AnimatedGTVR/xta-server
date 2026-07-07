package api

import (
	"net/http"

	"github.com/AnimatedGTVR/xta-server/internal/config"
	"github.com/AnimatedGTVR/xta-server/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Server struct {
	cfg *config.Config
	db  *db.DB
}

func NewServer(cfg *config.Config, database *db.DB) http.Handler {
	s := &Server{cfg: cfg, db: database}

	r := chi.NewRouter()

	if cfg.LogRequests {
		r.Use(middleware.RealIP)
		r.Use(Logger)
	}
	r.Use(middleware.Recoverer)

	health := func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
	r.Get("/healthz", health)
	r.Get("/api/v1/health", health)

	r.Route("/api/v1", func(r chi.Router) {
		// Public: machine enrollment
		r.Post("/machines/enroll", s.handleEnroll)

		// Public: auth
		r.Post("/auth/login", s.handleLogin)
		r.Post("/auth/refresh", s.handleRefresh)

		// Authenticated: machine agent endpoints
		r.Group(func(r chi.Router) {
			r.Use(s.BearerAuth)
			r.Get("/machines/{machineID}/heartbeat", s.handleHeartbeat)
			r.Get("/machines/{machineID}/policy", s.handleGetPolicy)
			r.Get("/orgs/{orgID}/users", s.handleListOrgUsers)
		})

		// Admin: full management API
		r.Group(func(r chi.Router) {
			r.Use(s.AdminAuth)
			r.Get("/admin/orgs", s.handleAdminListOrgs)
			r.Post("/admin/orgs", s.handleAdminCreateOrg)
			r.Get("/admin/orgs/{orgID}/users", s.handleAdminListUsers)
			r.Post("/admin/orgs/{orgID}/users", s.handleAdminCreateUser)
			r.Delete("/admin/orgs/{orgID}/users/{userID}", s.handleAdminDisableUser)
			r.Put("/admin/orgs/{orgID}/users/{userID}/role", s.handleAdminSetUserRole)
			r.Get("/admin/orgs/{orgID}/enrollment-tokens", s.handleAdminListTokens)
			r.Post("/admin/orgs/{orgID}/enrollment-tokens", s.handleAdminCreateToken)
			r.Put("/admin/orgs/{orgID}/policy", s.handleAdminSetOrgPolicy)
			r.Get("/admin/machines", s.handleAdminListMachines)
			r.Put("/admin/machines/{machineID}/policy", s.handleAdminSetMachinePolicy)
		})
	})

	return r
}
