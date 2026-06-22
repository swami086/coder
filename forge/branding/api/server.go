package api

import (
	"net/http"

	"cdr.dev/slog/v3"
)

// Server is the Forge BrandingProfile REST API server.
type Server struct {
	store  *Store
	coder  CoderBrandingClient
	logger slog.Logger
	mux    *http.ServeMux
	// adminToken is a static bearer token for direct API access.
	// Leave empty to require per-request RBAC via Coder.
	adminToken string
}

// NewServer constructs a Server.
func NewServer(store *Store, coder CoderBrandingClient, adminToken string, logger slog.Logger) *Server {
	s := &Server{
		store:      store,
		coder:      coder,
		logger:     logger.Named("branding"),
		adminToken: adminToken,
		mux:        http.NewServeMux(),
	}
	s.routes()
	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/branding", s.listProfiles)
	s.mux.HandleFunc("GET /api/v1/branding/{orgID}", s.getProfile)
	s.mux.HandleFunc("PUT /api/v1/branding/{orgID}", s.upsertProfile)
	s.mux.HandleFunc("DELETE /api/v1/branding/{orgID}", s.deleteProfile)
	s.mux.HandleFunc("POST /api/v1/branding/{orgID}/apply", s.applyProfile)
	s.mux.HandleFunc("GET /healthz", s.health)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
