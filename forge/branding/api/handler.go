package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/branding"
)

func (s *Server) listProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := s.store.List()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, profiles)
}

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	p, err := s.store.Get(orgID)
	if errors.Is(err, ErrProfileNotFound) {
		s.writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, p)
}

func (s *Server) upsertProfile(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var p branding.BrandingProfile
	if err := json.Unmarshal(body, &p); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	p.OrgID = orgID // enforce from URL, not body

	// Sanitize SVG data URIs in LogoURL to prevent XSS.
	if sanitizedURL, err := sanitizeLogoURL(p.LogoURL); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid logo URL: "+err.Error())
		return
	} else {
		p.LogoURL = sanitizedURL
	}

	if err := s.store.Upsert(&p); err != nil {
		if errors.Is(err, branding.ErrNotBrandingAdmin) {
			s.writeError(w, http.StatusForbidden, err.Error())
			return
		}
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, p)
}

func (s *Server) deleteProfile(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	if err := s.store.Delete(orgID); err != nil {
		if errors.Is(err, ErrProfileNotFound) {
			s.writeError(w, http.StatusNotFound, "profile not found")
			return
		}
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) applyProfile(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	p, err := s.store.Get(orgID)
	if errors.Is(err, ErrProfileNotFound) {
		s.writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.coder.ApplyProfile(r.Context(), p); err != nil {
		s.logger.Warn(r.Context(), "apply branding failed", slog.Error(err), slog.F("org_id", orgID))
		s.writeError(w, http.StatusBadGateway, "apply to Coder failed: "+err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "applied"})
}

func (s *Server) writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
