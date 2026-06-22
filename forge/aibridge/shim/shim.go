package shim

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"cdr.dev/slog/v3"
)

// Config holds Shim configuration loaded from environment variables.
type Config struct {
	// CoderURL is the Coder deployment base URL.
	CoderURL string
	// LiteLLMURL is the LiteLLM proxy base URL.
	LiteLLMURL string
	// LiteLLMMasterKey is the LiteLLM admin master key.
	LiteLLMMasterKey string
	// ListenAddr is the address the shim listens on.
	ListenAddr string
}

// Shim is an HTTP reverse proxy that authenticates Coder sessions and
// forwards requests to LiteLLM with a virtual key.
type Shim struct {
	config  Config
	coder   *CoderClient
	litellm *LiteLLMClient
	proxy   *httputil.ReverseProxy
	logger  slog.Logger
}

// New constructs a Shim.
func New(cfg Config, logger slog.Logger) (*Shim, error) {
	target, err := url.Parse(cfg.LiteLLMURL)
	if err != nil {
		return nil, fmt.Errorf("parse LiteLLM URL: %w", err)
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	// Preserve the original path.
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		req.Host = target.Host
	}

	return &Shim{
		config:  cfg,
		coder:   NewCoderClient(cfg.CoderURL),
		litellm: NewLiteLLMClient(cfg.LiteLLMURL, cfg.LiteLLMMasterKey),
		proxy:   proxy,
		logger:  logger.Named("forge.shim"),
	}, nil
}

// ServeHTTP implements http.Handler.
func (s *Shim) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Health check bypass.
	if r.URL.Path == "/healthz" {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Extract session token from Authorization header.
	sessionToken := extractBearerToken(r)
	if sessionToken == "" {
		http.Error(w, "missing Authorization: Bearer <coder-session-token>", http.StatusUnauthorized)
		return
	}

	ctx := r.Context()

	// Validate the session.
	user, err := s.coder.ValidateSession(ctx, sessionToken)
	if err != nil {
		s.logger.Warn(ctx, "shim: session validation failed", slog.Error(err))
		http.Error(w, "invalid or expired Coder session token", http.StatusUnauthorized)
		return
	}

	// Mint/retrieve virtual key.
	key, err := s.litellm.GetOrCreateKey(ctx, user.ID, user.Username)
	if err != nil {
		s.logger.Warn(ctx, "shim: key mint failed", slog.F("user_id", user.ID), slog.Error(err))
		http.Error(w, "AI Gateway unavailable", http.StatusBadGateway)
		return
	}

	// Clone request and swap Authorization header.
	r2 := r.Clone(ctx)
	r2.Header.Set("Authorization", "Bearer "+key.Key)
	// Provenance headers picked up by LiteLLM metadata logging.
	r2.Header.Set("X-Forge-User-ID", user.ID)
	r2.Header.Set("X-Forge-Username", user.Username)
	r2.Header.Set("X-Forge-Timestamp", time.Now().UTC().Format(time.RFC3339))

	s.logger.Debug(ctx, "shim: forwarding request",
		slog.F("user", user.Username),
		slog.F("path", r.URL.Path),
	)

	s.proxy.ServeHTTP(w, r2)
}

// extractBearerToken extracts the bearer token from the Authorization header.
func extractBearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		// Also check X-API-Key (OpenAI SDK compat).
		if xkey := r.Header.Get("X-API-Key"); xkey != "" {
			return xkey
		}
		return ""
	}
	return strings.TrimPrefix(auth, "Bearer ")
}
