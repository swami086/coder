package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/branding"
	"github.com/coder/coder/v2/forge/branding/api"
)

// mockCoderBrandingClient is a minimal implementation of CoderBrandingClient for tests.
type mockCoderBrandingClient struct {
	applied []*branding.BrandingProfile
}

func (m *mockCoderBrandingClient) ApplyProfile(_ context.Context, p *branding.BrandingProfile) error {
	m.applied = append(m.applied, p)
	return nil
}

func (m *mockCoderBrandingClient) IsOrgAdmin(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func TestBrandingAPI_UpsertAndGet(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	client := &mockCoderBrandingClient{}
	srv := api.NewServer(store, client, "", slog.Make())

	profile := branding.BrandingProfile{
		OrgID:   "org-abc",
		AppName: "MyOrg IDE",
		LogoURL: "https://example.com/logo.png",
	}
	body, _ := json.Marshal(profile)

	// PUT profile.
	req := httptest.NewRequest(http.MethodPut, "/api/v1/branding/org-abc", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())

	// GET profile.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/branding/org-abc", nil)
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	var got branding.BrandingProfile
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &got))
	require.Equal(t, "MyOrg IDE", got.AppName)
}

func TestBrandingAPI_GetNotFound(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	srv := api.NewServer(store, &mockCoderBrandingClient{}, "", slog.Make())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/branding/nonexistent", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusNotFound, rr.Code)
}

func TestBrandingAPI_Delete(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	srv := api.NewServer(store, &mockCoderBrandingClient{}, "", slog.Make())

	// Seed a profile directly via the store.
	p := &branding.BrandingProfile{OrgID: "org-del", AppName: "DelOrg", LogoURL: "https://x.com/l.png"}
	require.NoError(t, store.Upsert(p))

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/branding/org-del", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusNoContent, rr.Code)

	// Verify it's gone.
	_, err = store.Get("org-del")
	require.ErrorIs(t, err, api.ErrProfileNotFound)
}

func TestBrandingAPI_List(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	srv := api.NewServer(store, &mockCoderBrandingClient{}, "", slog.Make())

	// Seed two profiles.
	require.NoError(t, store.Upsert(&branding.BrandingProfile{OrgID: "org-1", AppName: "One", LogoURL: "https://x.com/1.png"}))
	require.NoError(t, store.Upsert(&branding.BrandingProfile{OrgID: "org-2", AppName: "Two", LogoURL: "https://x.com/2.png"}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/branding", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	var profiles []*branding.BrandingProfile
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &profiles))
	require.Len(t, profiles, 2)
}

func TestBrandingAPI_Apply(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	client := &mockCoderBrandingClient{}
	srv := api.NewServer(store, client, "", slog.Make())

	// Seed a profile.
	p := &branding.BrandingProfile{OrgID: "org-apply", AppName: "ApplyOrg", LogoURL: "https://x.com/a.png"}
	require.NoError(t, store.Upsert(p))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/branding/org-apply/apply", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	require.Len(t, client.applied, 1)
	require.Equal(t, "ApplyOrg", client.applied[0].AppName)
}

func TestStore_Upsert_Validation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)

	// Missing OrgID → should fail.
	err = store.Upsert(&branding.BrandingProfile{AppName: "Test"})
	require.Error(t, err)
}

func TestBrandingAPI_Health(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	srv := api.NewServer(store, &mockCoderBrandingClient{}, "", slog.Make())

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestBrandingAPI_LogoURL_InvalidScheme(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	srv := api.NewServer(store, &mockCoderBrandingClient{}, "", slog.Make())

	profile := branding.BrandingProfile{
		OrgID:   "org-svg-scheme",
		AppName: "Test",
		LogoURL: "ftp://example.com/logo.svg",
	}
	body, _ := json.Marshal(profile)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/branding/org-svg-scheme", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code, "ftp:// logo URL must be rejected")
}

func TestBrandingAPI_LogoURL_CleanSVGDataURI(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	srv := api.NewServer(store, &mockCoderBrandingClient{}, "", slog.Make())

	cleanSVG := `<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"/></svg>`
	encoded := base64.StdEncoding.EncodeToString([]byte(cleanSVG))
	dataURI := "data:image/svg+xml;base64," + encoded

	profile := branding.BrandingProfile{
		OrgID:   "org-svg-clean",
		AppName: "Test",
		LogoURL: dataURI,
	}
	body, _ := json.Marshal(profile)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/branding/org-svg-clean", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code, "clean SVG data URI must be accepted: %s", rr.Body.String())
}

func TestBrandingAPI_LogoURL_MaliciousSVGEventHandler(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	srv := api.NewServer(store, &mockCoderBrandingClient{}, "", slog.Make())

	// SVG with an event handler — sanitizer must reject with 400.
	maliciousSVG := `<svg xmlns="http://www.w3.org/2000/svg" onload="alert('xss')"><rect/></svg>`
	encoded := base64.StdEncoding.EncodeToString([]byte(maliciousSVG))
	dataURI := "data:image/svg+xml;base64," + encoded

	profile := branding.BrandingProfile{
		OrgID:   "org-svg-evil",
		AppName: "Test",
		LogoURL: dataURI,
	}
	body, _ := json.Marshal(profile)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/branding/org-svg-evil", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code, "SVG with onload event handler must be rejected")
}

func TestBrandingAPI_LogoURL_ScriptTagStripped(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := api.NewStore(dir)
	require.NoError(t, err)
	srv := api.NewServer(store, &mockCoderBrandingClient{}, "", slog.Make())

	// SVG with a script tag — sanitizer strips the script and accepts.
	svgWithScript := `<svg xmlns="http://www.w3.org/2000/svg"><script>evil()</script><circle r="5"/></svg>`
	encoded := base64.StdEncoding.EncodeToString([]byte(svgWithScript))
	dataURI := "data:image/svg+xml;base64," + encoded

	profile := branding.BrandingProfile{
		OrgID:   "org-svg-script",
		AppName: "Test",
		LogoURL: dataURI,
	}
	body, _ := json.Marshal(profile)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/branding/org-svg-script", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	// Script is stripped; the remaining SVG is safe, so upsert should succeed.
	require.Equal(t, http.StatusOK, rr.Code, "SVG with script tag should be sanitized and accepted: %s", rr.Body.String())

	// Verify the stored LogoURL no longer contains the script.
	var got branding.BrandingProfile
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &got))
	require.Contains(t, got.LogoURL, "data:image/svg+xml;base64,", "stored URL must be re-encoded as base64 data URI")

	decoded, err := base64.StdEncoding.DecodeString(got.LogoURL[len("data:image/svg+xml;base64,"):])
	require.NoError(t, err)
	require.NotContains(t, string(decoded), "<script", "stored SVG must not contain script tag")
	require.NotContains(t, string(decoded), "evil()", "stored SVG must not contain script content")
}
