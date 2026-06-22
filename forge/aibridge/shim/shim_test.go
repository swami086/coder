package shim_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/aibridge/shim"
)

func TestShim_HealthCheck(t *testing.T) {
	t.Parallel()

	coderServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"user-1","username":"alice","email":"alice@example.com"}`))
	}))
	defer coderServer.Close()

	litellmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer litellmServer.Close()

	s, err := shim.New(shim.Config{
		CoderURL:         coderServer.URL,
		LiteLLMURL:       litellmServer.URL,
		LiteLLMMasterKey: "test-key",
		ListenAddr:       ":0",
	}, slog.Make())
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestShim_RejectsNoToken(t *testing.T) {
	t.Parallel()

	litellmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer litellmServer.Close()

	s, err := shim.New(shim.Config{
		CoderURL:         "http://unused",
		LiteLLMURL:       litellmServer.URL,
		LiteLLMMasterKey: "key",
	}, slog.Make())
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
	require.Contains(t, rr.Body.String(), "missing Authorization")
}

// TestShim_ForwardsWithVirtualKey verifies the full session-to-virtual-key
// exchange path. A single LiteLLM server handles both admin endpoints
// (/key/list, /key/generate) and the proxy target (/v1/chat/completions),
// matching how the shim wires cfg.LiteLLMURL for both roles.
func TestShim_ForwardsWithVirtualKey(t *testing.T) {
	t.Parallel()

	coderServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"user-1","username":"alice","email":"alice@example.com"}`))
	}))
	defer coderServer.Close()

	var receivedAuth string
	// Combined LiteLLM server handles both admin API and proxy paths.
	litellmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key/list":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"keys":[]}`))
		case "/key/generate":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"key":"sk-virtual-abc","user_id":"user-1"}`))
		default:
			receivedAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"choices":[]}`))
		}
	}))
	defer litellmServer.Close()

	s, err := shim.New(shim.Config{
		CoderURL:         coderServer.URL,
		LiteLLMURL:       litellmServer.URL,
		LiteLLMMasterKey: "master-key",
	}, slog.Make())
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.Header.Set("Authorization", "Bearer coder-session-token")
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "Bearer sk-virtual-abc", receivedAuth, "virtual key should be forwarded")
}

// TestShim_ExtractBearerToken verifies that when a Bearer token is present the
// shim extracts it and attempts validation, rather than short-circuiting with
// the "missing Authorization" error.
func TestShim_ExtractBearerToken(t *testing.T) {
	t.Parallel()

	// Coder server that rejects the session, simulating an expired token.
	coderServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer coderServer.Close()

	litellmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer litellmServer.Close()

	s, err := shim.New(shim.Config{
		CoderURL:   coderServer.URL,
		LiteLLMURL: litellmServer.URL,
	}, slog.Make())
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.Header.Set("Authorization", "Bearer my-token")
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)

	// Token was extracted; shim attempted Coder validation (returns 401 for
	// invalid session, not the "missing Authorization" message).
	require.Equal(t, http.StatusUnauthorized, rr.Code)
	require.NotContains(t, rr.Body.String(), "missing Authorization",
		"token was present, extraction should have succeeded")
}

// TestShim_XAPIKeyFallback verifies that X-API-Key is accepted as a token
// source when Authorization header is absent.
func TestShim_XAPIKeyFallback(t *testing.T) {
	t.Parallel()

	coderServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify the session token was forwarded via Coder-Session-Token header.
		if r.Header.Get("Coder-Session-Token") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"user-2","username":"bob","email":"bob@example.com"}`))
	}))
	defer coderServer.Close()

	litellmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key/list":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"keys":[]}`))
		case "/key/generate":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"key":"sk-xapikey-xyz","user_id":"user-2"}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"choices":[]}`))
		}
	}))
	defer litellmServer.Close()

	s, err := shim.New(shim.Config{
		CoderURL:         coderServer.URL,
		LiteLLMURL:       litellmServer.URL,
		LiteLLMMasterKey: "master-key",
	}, slog.Make())
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.Header.Set("X-API-Key", "xapikey-session-token")
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
}
