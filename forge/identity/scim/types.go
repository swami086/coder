// Package scim provides a SCIM 2.0 server for the Forge identity pipeline.
// It provisions and deprovisions Coder users in response to IdP push events,
// replacing the enterprise/coderd/scim/ license-gated functionality.
package scim

import "encoding/json"

const (
	// SCIMSchemaUser is the SCIM 2.0 User schema URI.
	SCIMSchemaUser = "urn:ietf:params:scim:schemas:core:2.0:User"
	// SCIMSchemaListResponse is the SCIM 2.0 ListResponse schema URI.
	SCIMSchemaListResponse = "urn:ietf:params:scim:schemas:core:2.0:ListResponse"
	// SCIMSchemaError is the SCIM 2.0 Error schema URI.
	SCIMSchemaError = "urn:ietf:params:scim:schemas:core:2.0:Error"
)

// SCIMUser represents a SCIM 2.0 User resource.
type SCIMUser struct {
	Schemas    []string    `json:"schemas"`
	ID         string      `json:"id,omitempty"`
	ExternalID string      `json:"externalId,omitempty"`
	UserName   string      `json:"userName"`
	Active     bool        `json:"active"`
	Name       SCIMName    `json:"name,omitempty"`
	Emails     []SCIMEmail `json:"emails,omitempty"`
	Meta       *SCIMMeta   `json:"meta,omitempty"`
}

// SCIMName holds the SCIM user name components.
type SCIMName struct {
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
	Formatted  string `json:"formatted,omitempty"`
}

// SCIMEmail holds a SCIM email address.
type SCIMEmail struct {
	Value   string `json:"value"`
	Primary bool   `json:"primary,omitempty"`
	Type    string `json:"type,omitempty"`
}

// SCIMMeta holds SCIM resource metadata.
type SCIMMeta struct {
	ResourceType string `json:"resourceType,omitempty"`
	Location     string `json:"location,omitempty"`
}

// SCIMListResponse is a SCIM 2.0 list/query response.
type SCIMListResponse struct {
	Schemas      []string   `json:"schemas"`
	TotalResults int        `json:"totalResults"`
	StartIndex   int        `json:"startIndex"`
	ItemsPerPage int        `json:"itemsPerPage"`
	Resources    []SCIMUser `json:"Resources"`
}

// SCIMError is a SCIM 2.0 error response.
type SCIMError struct {
	Schemas []string `json:"schemas"`
	Status  string   `json:"status"`
	Detail  string   `json:"detail"`
}

// SCIMPatchOp is a SCIM 2.0 patch operation.
type SCIMPatchOp struct {
	Schemas    []string        `json:"schemas"`
	Operations []SCIMOperation `json:"Operations"`
}

// SCIMOperation is a single SCIM patch operation.
type SCIMOperation struct {
	Op    string          `json:"op"` // "add", "replace", "remove"
	Path  string          `json:"path,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
}

// PrimaryEmail returns the primary email address from the user's email list.
func (u *SCIMUser) PrimaryEmail() string {
	for _, e := range u.Emails {
		if e.Primary {
			return e.Value
		}
	}
	if len(u.Emails) > 0 {
		return u.Emails[0].Value
	}
	return ""
}
