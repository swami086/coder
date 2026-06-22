package scim

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"cdr.dev/slog/v3"
)

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	// SCIM list: return empty list (we don't cache users locally).
	w.Header().Set("Content-Type", "application/scim+json")
	writeJSON(w, SCIMListResponse{
		Schemas:      []string{SCIMSchemaListResponse},
		TotalResults: 0,
		StartIndex:   1,
		ItemsPerPage: 0,
		Resources:    []SCIMUser{},
	})
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	// We don't maintain a local user store; return a minimal response.
	w.Header().Set("Content-Type", "application/scim+json")
	writeJSON(w, SCIMUser{
		Schemas: []string{SCIMSchemaUser},
		ID:      id,
		Active:  true,
	})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "read body: "+err.Error())
		return
	}
	var user SCIMUser
	if err := json.Unmarshal(body, &user); err != nil {
		s.writeError(w, http.StatusBadRequest, "parse user: "+err.Error())
		return
	}

	email := user.PrimaryEmail()
	if email == "" {
		s.writeError(w, http.StatusBadRequest, "user must have at least one email")
		return
	}
	username := user.UserName
	if username == "" {
		username = strings.Split(email, "@")[0]
	}

	// Check if user already exists.
	coderID, err := s.coder.GetUserByEmail(r.Context(), email)
	if err != nil {
		s.logger.Warn(r.Context(), "scim: check existing user failed", slog.Error(err))
	}

	if coderID == "" {
		coderID, err = s.coder.CreateUser(r.Context(), username, email)
		if err != nil {
			s.logger.Error(r.Context(), "scim: create user failed", slog.Error(err))
			s.writeError(w, http.StatusInternalServerError, "create user: "+err.Error())
			return
		}
	}

	user.ID = coderID
	user.Schemas = []string{SCIMSchemaUser}
	user.Meta = &SCIMMeta{
		ResourceType: "User",
		Location:     fmt.Sprintf("%s/scim/v2/Users/%s", baseURL(r), coderID),
	}

	w.Header().Set("Content-Type", "application/scim+json")
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, user)
}

func (s *Server) putUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var user SCIMUser
	if err := json.Unmarshal(body, &user); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// PUT replaces the resource; handle activation/suspension.
	if user.Active {
		if err := s.coder.ActivateUser(r.Context(), id); err != nil {
			s.logger.Warn(r.Context(), "scim: activate user failed", slog.Error(err))
		}
	} else {
		if err := s.coder.SuspendUser(r.Context(), id); err != nil {
			s.logger.Warn(r.Context(), "scim: suspend user failed", slog.Error(err))
		}
	}

	user.ID = id
	user.Schemas = []string{SCIMSchemaUser}
	w.Header().Set("Content-Type", "application/scim+json")
	writeJSON(w, user)
}

func (s *Server) patchUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var patch SCIMPatchOp
	if err := json.Unmarshal(body, &patch); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	for _, op := range patch.Operations {
		if strings.ToLower(op.Op) == "replace" && strings.EqualFold(op.Path, "active") {
			var active bool
			if err := json.Unmarshal(op.Value, &active); err != nil {
				continue
			}
			if active {
				_ = s.coder.ActivateUser(r.Context(), id)
			} else {
				_ = s.coder.SuspendUser(r.Context(), id)
			}
		}
	}

	w.Header().Set("Content-Type", "application/scim+json")
	writeJSON(w, SCIMUser{
		Schemas: []string{SCIMSchemaUser},
		ID:      id,
		Active:  true,
	})
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.coder.SuspendUser(r.Context(), id); err != nil {
		s.logger.Warn(r.Context(), "scim: suspend on delete failed",
			slog.Error(err),
			slog.F("user_id", id),
		)
	}
	w.WriteHeader(http.StatusNoContent)
}

// baseURL extracts the base URL from the request.
func baseURL(r *http.Request) string {
	scheme := "https"
	if r.TLS == nil {
		scheme = "http"
	}
	return scheme + "://" + r.Host
}

// writeJSON encodes v as JSON to w, ignoring errors (best-effort).
func writeJSON(w http.ResponseWriter, v any) {
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}
