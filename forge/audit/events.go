// Package audit provides the Forge audit pipeline with typed event constructors.
package audit

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/sqlc-dev/pqtype"

	"github.com/coder/coder/v2/coderd/database"
)

// AIEvent creates an audit log entry for S1 AI Gateway events.
// action should be one of the database.AuditAction constants.
func AIEvent(userID uuid.UUID, action database.AuditAction, fields AIEventFields) database.AuditLog {
	raw, _ := json.Marshal(fields)
	return database.AuditLog{
		ID:               uuid.New(),
		Time:             time.Now(),
		UserID:           userID,
		Action:           action,
		ResourceType:     database.ResourceTypeApiKey,
		ResourceID:       uuid.New(),
		AdditionalFields: json.RawMessage(raw),
		StatusCode:       200,
		RequestID:        uuid.New(),
		// Zero values for unused fields.
		OrganizationID: uuid.Nil,
		Ip:             pqtype.Inet{},
		UserAgent:      sql.NullString{},
		ResourceTarget: "",
		Diff:           json.RawMessage("{}"),
		ResourceIcon:   "",
	}
}

// AIEventFields are the additional fields captured for AI Gateway events.
type AIEventFields struct {
	Model        string  `json:"model"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
	Provider     string  `json:"provider"`
	Blocked      bool    `json:"blocked"`
	BlockReason  string  `json:"block_reason,omitempty"`
}

// BoundaryEvent creates an audit log entry for S2 Agent Firewall events.
func BoundaryEvent(userID uuid.UUID, action database.AuditAction, fields BoundaryEventFields) database.AuditLog {
	raw, _ := json.Marshal(fields)
	return database.AuditLog{
		ID:               uuid.New(),
		Time:             time.Now(),
		UserID:           userID,
		Action:           action,
		ResourceType:     database.ResourceTypeWorkspace,
		ResourceID:       uuid.New(),
		AdditionalFields: json.RawMessage(raw),
		StatusCode:       200,
		RequestID:        uuid.New(),
		OrganizationID:   uuid.Nil,
		Ip:               pqtype.Inet{},
		UserAgent:        sql.NullString{},
		ResourceTarget:   "",
		Diff:             json.RawMessage("{}"),
		ResourceIcon:     "",
	}
}

// BoundaryEventFields are the additional fields captured for egress firewall events.
type BoundaryEventFields struct {
	Domain      string `json:"domain"`
	Allowed     bool   `json:"allowed"`
	WorkspaceID string `json:"workspace_id"`
	Reason      string `json:"reason,omitempty"`
}

// IdentityEvent creates an audit log entry for S4 Identity & Access events.
func IdentityEvent(userID uuid.UUID, action database.AuditAction, fields IdentityEventFields) database.AuditLog {
	raw, _ := json.Marshal(fields)
	return database.AuditLog{
		ID:               uuid.New(),
		Time:             time.Now(),
		UserID:           userID,
		Action:           action,
		ResourceType:     database.ResourceTypeUser,
		ResourceID:       userID,
		AdditionalFields: json.RawMessage(raw),
		StatusCode:       200,
		RequestID:        uuid.New(),
		OrganizationID:   uuid.Nil,
		Ip:               pqtype.Inet{},
		UserAgent:        sql.NullString{},
		ResourceTarget:   "",
		Diff:             json.RawMessage("{}"),
		ResourceIcon:     "",
	}
}

// IdentityEventFields captures S4 identity lifecycle details.
type IdentityEventFields struct {
	Operation  string `json:"operation"` // "provision", "deprovision", "role_sync", "group_sync"
	ExternalID string `json:"external_id,omitempty"`
	OrgID      string `json:"org_id,omitempty"`
}

// GovernanceEvent creates an audit log entry for S6 Resource Governance events.
func GovernanceEvent(userID uuid.UUID, action database.AuditAction, fields GovernanceEventFields) database.AuditLog {
	raw, _ := json.Marshal(fields)
	return database.AuditLog{
		ID:               uuid.New(),
		Time:             time.Now(),
		UserID:           userID,
		Action:           action,
		ResourceType:     database.ResourceTypeWorkspace,
		ResourceID:       uuid.New(),
		AdditionalFields: json.RawMessage(raw),
		StatusCode:       200,
		RequestID:        uuid.New(),
		OrganizationID:   uuid.Nil,
		Ip:               pqtype.Inet{},
		UserAgent:        sql.NullString{},
		ResourceTarget:   "",
		Diff:             json.RawMessage("{}"),
		ResourceIcon:     "",
	}
}

// GovernanceEventFields captures resource governance enforcement details.
type GovernanceEventFields struct {
	Operation   string `json:"operation"` // "quota_check", "dormancy_warn", "dormancy_delete", "autostop"
	WorkspaceID string `json:"workspace_id,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Enforced    bool   `json:"enforced"`
}

// SessionEvent creates an audit log entry for workspace connect/disconnect events.
// FORGE-502.
func SessionEvent(userID uuid.UUID, action database.AuditAction, fields SessionEventFields) database.AuditLog {
	raw, _ := json.Marshal(fields)
	return database.AuditLog{
		ID:               uuid.New(),
		Time:             time.Now(),
		UserID:           userID,
		Action:           action,
		ResourceType:     database.ResourceTypeWorkspace,
		ResourceID:       uuid.New(),
		AdditionalFields: json.RawMessage(raw),
		StatusCode:       200,
		RequestID:        uuid.New(),
		OrganizationID:   uuid.Nil,
		Ip:               pqtype.Inet{},
		UserAgent:        sql.NullString{},
		ResourceTarget:   "",
		Diff:             json.RawMessage("{}"),
		ResourceIcon:     "",
	}
}

// SessionEventFields captures workspace session connect/disconnect details.
type SessionEventFields struct {
	WorkspaceID      string `json:"workspace_id"`
	WorkspaceOwnerID string `json:"workspace_owner_id,omitempty"`
	Method           string `json:"method"` // "ssh", "browser", "vscode"
	ClientIP         string `json:"client_ip,omitempty"`
	Template         string `json:"template,omitempty"`
	Duration         string `json:"duration,omitempty"` // human-readable duration on disconnect
}

// CommandEvent creates an audit log entry for workspace command metadata events.
// Enterprise only — Community logs nothing. FORGE-503.
func CommandEvent(userID uuid.UUID, action database.AuditAction, fields CommandEventFields) database.AuditLog {
	raw, _ := json.Marshal(fields)
	return database.AuditLog{
		ID:               uuid.New(),
		Time:             time.Now(),
		UserID:           userID,
		Action:           action,
		ResourceType:     database.ResourceTypeWorkspace,
		ResourceID:       uuid.New(),
		AdditionalFields: json.RawMessage(raw),
		StatusCode:       200,
		RequestID:        uuid.New(),
		OrganizationID:   uuid.Nil,
		Ip:               pqtype.Inet{},
		UserAgent:        sql.NullString{},
		ResourceTarget:   "",
		Diff:             json.RawMessage("{}"),
		ResourceIcon:     "",
	}
}

// CommandEventFields captures workspace shell command metadata.
// Full command text is NOT stored to preserve privacy; only metadata is logged.
type CommandEventFields struct {
	WorkspaceID string `json:"workspace_id"`
	Command     string `json:"command"` // first token only (the binary name)
	ExitCode    int    `json:"exit_code"`
	Cwd         string `json:"cwd,omitempty"`
	Shell       string `json:"shell,omitempty"`
}
