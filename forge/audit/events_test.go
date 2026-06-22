package audit_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit"
)

func TestAIEvent(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	ev := audit.AIEvent(userID, database.AuditActionWrite, audit.AIEventFields{
		Model:        "gpt-4o",
		InputTokens:  100,
		OutputTokens: 200,
		CostUSD:      0.005,
		Provider:     "openai",
	})
	require.Equal(t, userID, ev.UserID)
	require.Equal(t, database.AuditActionWrite, ev.Action)
	require.NotEmpty(t, ev.AdditionalFields)
}

func TestBoundaryEvent(t *testing.T) {
	t.Parallel()
	ev := audit.BoundaryEvent(uuid.New(), database.AuditActionWrite, audit.BoundaryEventFields{
		Domain:  "api.openai.com",
		Allowed: false,
		Reason:  "not in allow-list",
	})
	require.Equal(t, database.AuditActionWrite, ev.Action)
}

func TestGovernanceEvent(t *testing.T) {
	t.Parallel()
	ev := audit.GovernanceEvent(uuid.New(), database.AuditActionDelete, audit.GovernanceEventFields{
		Operation:   "dormancy_delete",
		WorkspaceID: "ws-123",
		Enforced:    true,
	})
	require.Equal(t, database.AuditActionDelete, ev.Action)
}
