package backends_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	gomock "go.uber.org/mock/gomock"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/database/dbmock"
	"github.com/coder/coder/v2/forge/audit/backends"
)

func TestPostgresBackend_Export(t *testing.T) {
	t.Parallel()

	t.Run("CallsInsertAuditLog", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		store := dbmock.NewMockStore(ctrl)

		alog := database.AuditLog{
			ID:     uuid.New(),
			UserID: uuid.New(),
		}
		params := database.InsertAuditLogParams{
			ID:               alog.ID,
			Time:             alog.Time,
			UserID:           alog.UserID,
			OrganizationID:   alog.OrganizationID,
			Ip:               alog.Ip,
			UserAgent:        alog.UserAgent,
			ResourceType:     alog.ResourceType,
			ResourceID:       alog.ResourceID,
			ResourceTarget:   alog.ResourceTarget,
			Action:           alog.Action,
			Diff:             alog.Diff,
			StatusCode:       alog.StatusCode,
			AdditionalFields: alog.AdditionalFields,
			RequestID:        alog.RequestID,
			ResourceIcon:     alog.ResourceIcon,
		}

		store.EXPECT().
			InsertAuditLog(gomock.Any(), params).
			Return(alog, nil)

		b := backends.NewPostgres(store)
		err := b.Export(context.Background(), alog)
		require.NoError(t, err)
	})

	t.Run("ReturnsErrorOnDBFailure", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		store := dbmock.NewMockStore(ctrl)

		alog := database.AuditLog{ID: uuid.New()}

		store.EXPECT().
			InsertAuditLog(gomock.Any(), gomock.Any()).
			Return(database.AuditLog{}, errors.New("db error"))

		b := backends.NewPostgres(store)
		err := b.Export(context.Background(), alog)
		require.Error(t, err)
		require.Contains(t, err.Error(), "insert audit log")
	})
}
