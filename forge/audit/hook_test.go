package audit_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	gomock "go.uber.org/mock/gomock"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/database/dbmock"
	forgeaudit "github.com/coder/coder/v2/forge/audit"
)

// TestMaybeForgeAuditor does not call t.Parallel at the top level because Go
// panics if t.Setenv is called in a subtest of a parallel parent.
func TestMaybeForgeAuditor(t *testing.T) {
	t.Run("ReturnsNopWhenUnset", func(t *testing.T) {
		t.Setenv("FORGE_AUDIT", "")

		ctrl := gomock.NewController(t)
		store := dbmock.NewMockStore(ctrl)

		auditor := forgeaudit.MaybeForgeAuditor(store, slog.Make())
		// Nop Export must succeed without touching the store.
		err := auditor.Export(context.Background(), database.AuditLog{})
		require.NoError(t, err)
	})

	t.Run("ReturnsForgeAuditorWhenEnabled", func(t *testing.T) {
		t.Setenv("FORGE_AUDIT", "1")

		ctrl := gomock.NewController(t)
		store := dbmock.NewMockStore(ctrl)
		store.EXPECT().
			InsertAuditLog(gomock.Any(), gomock.Any()).
			Return(database.AuditLog{}, nil).
			AnyTimes()

		auditor := forgeaudit.MaybeForgeAuditor(store, slog.Make())
		_, ok := auditor.(*forgeaudit.ForgeAuditor)
		require.True(t, ok, "expected *ForgeAuditor when FORGE_AUDIT=1")
	})
}
