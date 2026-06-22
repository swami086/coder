//go:build integration

// Package integration_test contains end-to-end smoke tests for the S1 AI Bridge
// subsystem verifying PP-10 acceptance criteria.
package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"cdr.dev/slog/v3/sloggers/slogtest"
	aibrecorder "github.com/coder/coder/v2/aibridge/recorder"
	"github.com/coder/coder/v2/forge/aibridge/mcp"
	forgrecorder "github.com/coder/coder/v2/forge/aibridge/recorder"
)

// fakeBaseRecorder records calls and always succeeds.
type fakeBaseRecorder struct {
	interceptions []*aibrecorder.InterceptionRecord
}

func (f *fakeBaseRecorder) RecordInterception(_ context.Context, req *aibrecorder.InterceptionRecord) error {
	f.interceptions = append(f.interceptions, req)
	return nil
}

func (f *fakeBaseRecorder) RecordInterceptionEnded(_ context.Context, _ *aibrecorder.InterceptionRecordEnded) error {
	return nil
}

func (f *fakeBaseRecorder) RecordTokenUsage(_ context.Context, _ *aibrecorder.TokenUsageRecord) error {
	return nil
}

func (f *fakeBaseRecorder) RecordPromptUsage(_ context.Context, _ *aibrecorder.PromptUsageRecord) error {
	return nil
}

func (f *fakeBaseRecorder) RecordToolUsage(_ context.Context, _ *aibrecorder.ToolUsageRecord) error {
	return nil
}

func (f *fakeBaseRecorder) RecordModelThought(_ context.Context, _ *aibrecorder.ModelThoughtRecord) error {
	return nil
}

var _ aibrecorder.Recorder = (*fakeBaseRecorder)(nil)

// fakeBudgetSource returns a fixed BudgetInfo.
type fakeBudgetSource struct {
	info forgrecorder.BudgetInfo
}

func (f *fakeBudgetSource) BudgetFor(_ context.Context, _ string) (forgrecorder.BudgetInfo, error) {
	return f.info, nil
}

// sinkCounter counts EmitInterception calls (best-effort).
type sinkCounter struct {
	count int
}

func (s *sinkCounter) EmitInterception(_ context.Context, _ *aibrecorder.InterceptionRecord) error {
	s.count++
	return nil
}

func (s *sinkCounter) EmitToken(_ context.Context, _ *aibrecorder.TokenUsageRecord) error {
	return nil
}

// TestForgeRecorder_Attribution verifies PP-10:
// a chat completion is attributed to the initiator and the base recorder is called.
func TestForgeRecorder_Attribution(t *testing.T) {
	t.Parallel()

	logger := slogtest.Make(t, nil)
	base := &fakeBaseRecorder{}
	source := &fakeBudgetSource{info: forgrecorder.BudgetInfo{LimitUSD: 100, SpentUSD: 0}}
	gate := forgrecorder.NewBudgetGate(source, false, logger)
	sink := &sinkCounter{}

	fr := forgrecorder.NewForgeRecorder(base, gate, sink, logger)

	rec := &aibrecorder.InterceptionRecord{
		ID:             "intcpt-1",
		InitiatorID:    "user-1",
		Model:          "claude-3",
		Provider:       "anthropic",
		CredentialKind: "centralized",
	}
	err := fr.RecordInterception(context.Background(), rec)
	require.NoError(t, err)

	// PP-10: base recorder received the call (attribution stored).
	require.Len(t, base.interceptions, 1, "base recorder must receive the interception")
	assert.Equal(t, "user-1", base.interceptions[0].InitiatorID)

	// PP-10: sink received the event (provenance fan-out).
	assert.Equal(t, 1, sink.count, "sink must receive one EmitInterception call")
}

// TestForgeRecorder_BudgetDeny verifies PP-10:
// a request from an over-budget initiator with enforce=true is denied and
// the base recorder is NOT called (upstream LLM call aborted).
func TestForgeRecorder_BudgetDeny(t *testing.T) {
	t.Parallel()

	logger := slogtest.Make(t, nil)
	base := &fakeBaseRecorder{}
	// Budget: limit 0.01 USD, spent 99.99 USD => over budget.
	source := &fakeBudgetSource{info: forgrecorder.BudgetInfo{LimitUSD: 0.01, SpentUSD: 99.99}}
	gate := forgrecorder.NewBudgetGate(source, true, logger) // enforce=true

	fr := forgrecorder.NewForgeRecorder(base, gate, nil, logger)

	err := fr.RecordInterception(context.Background(), &aibrecorder.InterceptionRecord{
		ID:             "intcpt-2",
		InitiatorID:    "user-2",
		Model:          "gpt-4o",
		Provider:       "openai",
		CredentialKind: "centralized",
	})

	// PP-10: request is denied with ErrBudgetExceeded.
	require.Error(t, err)
	require.ErrorIs(t, err, forgrecorder.ErrBudgetExceeded, "must return ErrBudgetExceeded when over-budget and enforce=true")

	// PP-10: base recorder must NOT be called (upstream LLM call aborted).
	assert.Empty(t, base.interceptions, "base recorder must not receive a call when budget is denied")
}

// TestMCPPolicy_NonAllowlisted_Denied verifies PP-10:
// MCP deny-by-default: tools not in the allow-list are denied, approved tools succeed.
func TestMCPPolicy_NonAllowlisted_Denied(t *testing.T) {
	t.Parallel()

	policy := mcp.Policy{
		Rules: []mcp.Rule{
			{Server: "coder", Tools: []string{"list_workspaces"}},
		},
	}

	// PP-10: non-allowlisted tool is denied.
	assert.False(t, policy.Allowed("github", "create_pr"), "non-allowlisted server must be denied")
	assert.False(t, policy.Allowed("coder", "delete_workspace"), "non-allowlisted tool must be denied")

	// PP-10: approved tool succeeds.
	assert.True(t, policy.Allowed("coder", "list_workspaces"), "allowlisted tool must be allowed")
}

// TestMCPPolicy_FilterServers verifies PP-10:
// FilterServers strips servers that are not in the allow-list.
func TestMCPPolicy_FilterServers(t *testing.T) {
	t.Parallel()

	policy := mcp.Policy{
		Rules: []mcp.Rule{
			{Server: "coder", Tools: []string{"list_workspaces"}},
		},
	}
	servers := []mcp.MCPServerConfig{
		{Name: "coder"},
		{Name: "github"},
	}
	filtered := policy.FilterServers(servers)

	require.Len(t, filtered, 1, "FilterServers must remove non-allowlisted servers")
	assert.Equal(t, "coder", filtered[0].Name)
}

// TestAtomicSink_Reachable verifies that AtomicSink POSTs to the configured endpoint.
func TestAtomicSink_Reachable(t *testing.T) {
	t.Parallel()

	var received bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = true
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	logger := slogtest.Make(t, nil)
	sink := forgrecorder.NewAtomicSink(srv.URL, logger)

	err := sink.EmitInterception(context.Background(), &aibrecorder.InterceptionRecord{
		ID:          "intcpt-3",
		InitiatorID: "user-3",
		Provider:    "anthropic",
		Model:       "claude-3",
	})
	// Errors are best-effort; we just verify the endpoint was contacted.
	_ = err
	assert.True(t, received, "AtomicSink must POST to the configured endpoint")
}
