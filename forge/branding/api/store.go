// Package api provides the Forge BrandingProfile REST API sidecar.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/coder/coder/v2/forge/branding"
)

// ErrProfileNotFound is returned when a BrandingProfile does not exist for the org.
var ErrProfileNotFound = errors.New("forge branding: profile not found")

// Store persists BrandingProfiles as JSON files in a directory.
// One file per org: {dir}/{orgID}.json
type Store struct {
	dir string
}

// NewStore constructs a Store at the given directory.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create branding store dir: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Get retrieves the BrandingProfile for the given org.
func (s *Store) Get(orgID string) (*branding.BrandingProfile, error) {
	path := s.profilePath(orgID)
	data, err := os.ReadFile(path) //nolint:gosec
	if os.IsNotExist(err) {
		return nil, ErrProfileNotFound
	}
	if err != nil {
		return nil, err
	}
	var p branding.BrandingProfile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("unmarshal profile: %w", err)
	}
	return &p, nil
}

// Upsert writes or replaces the BrandingProfile for the given org.
func (s *Store) Upsert(p *branding.BrandingProfile) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.profilePath(p.OrgID), data, 0o600)
}

// Delete removes the BrandingProfile for the given org.
func (s *Store) Delete(orgID string) error {
	err := os.Remove(s.profilePath(orgID))
	if os.IsNotExist(err) {
		return ErrProfileNotFound
	}
	return err
}

// List returns all stored BrandingProfiles.
func (s *Store) List() ([]*branding.BrandingProfile, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	var out []*branding.BrandingProfile
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		orgID := e.Name()[:len(e.Name())-5] // strip .json
		p, err := s.Get(orgID)
		if err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) profilePath(orgID string) string {
	return filepath.Join(s.dir, orgID+".json")
}
