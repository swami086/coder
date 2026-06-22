package bridge

import (
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// OrgMapping maps Keycloak group names to Coder organization IDs.
// Groups not in the map fall back to the default org.
type OrgMapping struct {
	// DefaultOrgID is the fallback org for users whose groups are not mapped.
	DefaultOrgID uuid.UUID
	// GroupOrgMap maps Keycloak group name -> Coder org UUID.
	GroupOrgMap map[string]uuid.UUID
}

// OrgMappingFile is the YAML format for the org mapping config file.
// Example:
//
//	default_org_id: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
//	group_orgs:
//	  platform-team: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
//	  security-team: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
type OrgMappingFile struct {
	DefaultOrgID string            `yaml:"default_org_id"`
	GroupOrgs    map[string]string `yaml:"group_orgs"`
}

// LoadOrgMapping loads an OrgMapping from a YAML file.
// Returns a mapping with only the default org if path is empty.
func LoadOrgMapping(defaultOrgID uuid.UUID, path string) (*OrgMapping, error) {
	m := &OrgMapping{
		DefaultOrgID: defaultOrgID,
		GroupOrgMap:  make(map[string]uuid.UUID),
	}
	if path == "" {
		return m, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil {
		return nil, fmt.Errorf("org mapping: read file: %w", err)
	}
	var f OrgMappingFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("org mapping: parse YAML: %w", err)
	}
	if f.DefaultOrgID != "" {
		id, err := uuid.Parse(f.DefaultOrgID)
		if err != nil {
			return nil, fmt.Errorf("org mapping: invalid default_org_id: %w", err)
		}
		m.DefaultOrgID = id
	}
	for group, orgStr := range f.GroupOrgs {
		id, err := uuid.Parse(orgStr)
		if err != nil {
			return nil, fmt.Errorf("org mapping: invalid org ID for group %q: %w", group, err)
		}
		m.GroupOrgMap[group] = id
	}
	return m, nil
}

// LoadOrgMappingFromEnv reads the mapping from FORGE_ORG_MAPPING_FILE env var.
func LoadOrgMappingFromEnv(defaultOrgID uuid.UUID) (*OrgMapping, error) {
	return LoadOrgMapping(defaultOrgID, os.Getenv("FORGE_ORG_MAPPING_FILE"))
}

// OrgIDsForGroups returns the set of unique org IDs that the given groups map to.
// Always includes the default org if no specific mapping exists for any group.
func (m *OrgMapping) OrgIDsForGroups(groups []string) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{})
	var out []uuid.UUID

	for _, g := range groups {
		if orgID, ok := m.GroupOrgMap[g]; ok {
			if _, already := seen[orgID]; !already {
				seen[orgID] = struct{}{}
				out = append(out, orgID)
			}
		}
	}

	if len(out) == 0 {
		// No specific mapping found; use default.
		out = append(out, m.DefaultOrgID)
	}
	return out
}

// ParseEnvMapping parses a comma-separated list of "group=orgID" pairs from an
// env var (e.g. FORGE_ORG_GROUPS="platform-team=orgid1,security=orgid2").
func ParseEnvMapping(envValue string) (map[string]uuid.UUID, error) {
	result := make(map[string]uuid.UUID)
	if envValue == "" {
		return result, nil
	}
	for _, pair := range strings.Split(envValue, ",") {
		parts := strings.SplitN(strings.TrimSpace(pair), "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid pair %q (expected group=orgID)", pair)
		}
		group := strings.TrimSpace(parts[0])
		orgID, err := uuid.Parse(strings.TrimSpace(parts[1]))
		if err != nil {
			return nil, fmt.Errorf("invalid org ID in %q: %w", pair, err)
		}
		result[group] = orgID
	}
	return result, nil
}
