package scim

import (
	"net/http"

	"cdr.dev/slog/v3"
)

// Server is the SCIM 2.0 HTTP server.
type Server struct {
	coder  CoderClient
	token  string // Bearer token for SCIM endpoint authentication.
	logger slog.Logger
	mux    *http.ServeMux
}

// NewServer constructs a SCIM server.
// token is the shared secret that IdPs must include as "Bearer <token>" in
// the Authorization header. Leave empty to disable auth (not recommended).
func NewServer(coder CoderClient, token string, logger slog.Logger) *Server {
	s := &Server{
		coder:  coder,
		token:  token,
		logger: logger.Named("scim"),
		mux:    http.NewServeMux(),
	}
	s.routes()
	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /scim/v2/ServiceProviderConfig", s.authMiddleware(s.serviceProviderConfig))
	s.mux.HandleFunc("GET /scim/v2/Users", s.authMiddleware(s.listUsers))
	s.mux.HandleFunc("GET /scim/v2/Users/{id}", s.authMiddleware(s.getUser))
	s.mux.HandleFunc("POST /scim/v2/Users", s.authMiddleware(s.createUser))
	s.mux.HandleFunc("PUT /scim/v2/Users/{id}", s.authMiddleware(s.putUser))
	s.mux.HandleFunc("PATCH /scim/v2/Users/{id}", s.authMiddleware(s.patchUser))
	s.mux.HandleFunc("DELETE /scim/v2/Users/{id}", s.authMiddleware(s.deleteUser))
}

// authMiddleware validates the Bearer token if one is configured.
func (s *Server) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.token != "" {
			auth := r.Header.Get("Authorization")
			if auth != "Bearer "+s.token {
				s.writeError(w, http.StatusUnauthorized, "invalid SCIM bearer token")
				return
			}
		}
		next(w, r)
	}
}

// writeError writes a SCIM 2.0 error response.
func (s *Server) writeError(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/scim+json")
	w.WriteHeader(status)
	writeJSON(w, SCIMError{
		Schemas: []string{SCIMSchemaError},
		Status:  http.StatusText(status),
		Detail:  detail,
	})
}

// serviceProviderConfig returns the SCIM Service Provider Configuration.
func (s *Server) serviceProviderConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/scim+json")
	writeJSON(w, map[string]any{
		"schemas":        []string{"urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"},
		"patch":          map[string]any{"supported": true},
		"bulk":           map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":         map[string]any{"supported": false, "maxResults": 200},
		"changePassword": map[string]any{"supported": false},
		"sort":           map[string]any{"supported": false},
		"etag":           map[string]any{"supported": false},
	})
}
