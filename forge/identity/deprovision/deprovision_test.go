package deprovision

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeCoderRevoker struct {
	called bool
	err    error
}

func (f *fakeCoderRevoker) RevokeUserSessions(_ context.Context, _ uuid.UUID) error {
	f.called = true
	return f.err
}

type fakeAibridgeRevoker struct {
	called bool
	err    error
}

func (f *fakeAibridgeRevoker) RevokeKey(_ context.Context, _ uuid.UUID) error {
	f.called = true
	return f.err
}

func TestDeprovision_BothSucceed(t *testing.T) {
	t.Parallel()

	cr := &fakeCoderRevoker{}
	ar := &fakeAibridgeRevoker{}
	d := New(cr, ar)

	err := d.Deprovision(context.Background(), uuid.New())
	require.NoError(t, err)
	assert.True(t, cr.called)
	assert.True(t, ar.called)
}

func TestDeprovision_CoderFailsAibridgeStillCalled(t *testing.T) {
	t.Parallel()

	coderErr := errors.New("coder session revocation failed")
	cr := &fakeCoderRevoker{err: coderErr}
	ar := &fakeAibridgeRevoker{}
	d := New(cr, ar)

	err := d.Deprovision(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, coderErr)
	assert.True(t, ar.called, "aibridge must be called even when Coder fails")
}

func TestDeprovision_AibridgeFailsErrorContainsIt(t *testing.T) {
	t.Parallel()

	aibridgeErr := errors.New("aibridge key revocation failed")
	cr := &fakeCoderRevoker{}
	ar := &fakeAibridgeRevoker{err: aibridgeErr}
	d := New(cr, ar)

	err := d.Deprovision(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, aibridgeErr)
	assert.True(t, cr.called)
}
