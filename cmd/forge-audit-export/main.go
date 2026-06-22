// Package main is the forge-audit-export HTTP server.
// It provides a compliance bundle export endpoint for Auditor-role users.
// The server fetches audit logs from a Coder deployment and returns a signed
// ZIP bundle for the requested date range.
//
// Environment variables:
//
//	CODER_URL           - Coder deployment base URL (required)
//	CODER_TOKEN         - Session token with audit read permission (required)
//	FORGE_SIGNING_KEY   - HMAC-SHA256 signing key for bundles (optional)
//	FORGE_EXPORT_ADDR   - Listen address (default: :8445)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cdr.dev/slog/v3"
	"cdr.dev/slog/v3/sloggers/sloghuman"
	"github.com/coder/coder/v2/forge/audit/compliance"
)

func main() {
	logger := slog.Make(sloghuman.Sink(os.Stderr))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error(ctx, "forge-audit-export: fatal", slog.Error(err))
		os.Exit(1)
	}
}

func run(ctx context.Context, logger slog.Logger) error {
	coderURL := mustEnv("CODER_URL")
	coderToken := mustEnv("CODER_TOKEN")
	signingKey := []byte(os.Getenv("FORGE_SIGNING_KEY"))
	addr := getEnvOrDefault("FORGE_EXPORT_ADDR", ":8445")

	src := &coderAuditLogSource{
		baseURL:    coderURL,
		token:      coderToken,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
	exp := compliance.NewBundleExporter(src, signingKey)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/audit/export", func(w http.ResponseWriter, r *http.Request) {
		fromStr := r.URL.Query().Get("from")
		toStr := r.URL.Query().Get("to")

		from, err := time.Parse(time.RFC3339, fromStr)
		if err != nil {
			http.Error(w, "invalid 'from' param (RFC3339 required)", http.StatusBadRequest)
			return
		}
		to, err := time.Parse(time.RFC3339, toStr)
		if err != nil {
			http.Error(w, "invalid 'to' param (RFC3339 required)", http.StatusBadRequest)
			return
		}

		result, err := exp.Export(r.Context(), from, to)
		if err != nil {
			logger.Error(r.Context(), "forge-audit-export: export failed", slog.Error(err))
			http.Error(w, "export failed: "+err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition",
			fmt.Sprintf(`attachment; filename="audit-export-%s.zip"`, from.UTC().Format("2006-01-02")))
		if result.Signature != "" {
			w.Header().Set("X-Forge-Signature", result.Signature)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(result.ZIP)
	})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	logger.Info(ctx, "forge-audit-export: listening", slog.F("addr", addr))
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// coderAuditLogSource queries audit logs from the Coder REST API.
// It returns raw JSON entries to avoid depending on database.AuditLog's
// complex DB-specific types (pqtype.Inet, sql.NullString, etc.).
type coderAuditLogSource struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

var _ compliance.AuditLogSource = (*coderAuditLogSource)(nil)

func (c *coderAuditLogSource) ListAuditLogsRaw(ctx context.Context, from, to time.Time) ([]json.RawMessage, error) {
	url := fmt.Sprintf("%s/api/v2/audit?limit=1000&after_time=%s&before_time=%s",
		c.baseURL,
		from.UTC().Format(time.RFC3339),
		to.UTC().Format(time.RFC3339),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Coder-Session-Token", c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusForbidden, http.StatusUnauthorized:
		return nil, fmt.Errorf("list audit logs: access denied (%d), check CODER_TOKEN permissions", resp.StatusCode)
	case http.StatusOK:
		// handled below
	default:
		return nil, fmt.Errorf("list audit logs: unexpected status %d", resp.StatusCode)
	}

	// The Coder audit API returns {"audit": [...]}. We preserve each entry
	// as raw JSON so the compliance bundle stores exactly what the API returns.
	var body struct {
		Audit []json.RawMessage `json:"audit"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode audit logs: %w", err)
	}
	return body.Audit, nil
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		fmt.Fprintf(os.Stderr, "fatal: required env var %s is not set\n", key)
		os.Exit(1)
	}
	return v
}

func getEnvOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
