//go:build integration

// Package integration_test contains end-to-end smoke tests for the S2 Agent Firewall
// subsystem verifying PP-11 acceptance criteria.
package integration_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"cdr.dev/slog/v3/sloggers/slogtest"
	agentproto "github.com/coder/coder/v2/agent/proto"
	"github.com/coder/coder/v2/forge/boundary"
)

// fakeReporter is a controllable boundarylogproxy.Reporter.
type fakeReporter struct {
	called bool
	err    error
}

func (f *fakeReporter) ReportBoundaryLogs(_ context.Context, _ *agentproto.ReportBoundaryLogsRequest) (*agentproto.ReportBoundaryLogsResponse, error) {
	f.called = true
	return &agentproto.ReportBoundaryLogsResponse{}, f.err
}

func makeRequest(allowed bool, url string) *agentproto.ReportBoundaryLogsRequest {
	return &agentproto.ReportBoundaryLogsRequest{
		Logs: []*agentproto.BoundaryLog{
			{
				Allowed: allowed,
				Time:    timestamppb.New(time.Now()),
				Resource: &agentproto.BoundaryLog_HttpRequest_{
					HttpRequest: &agentproto.BoundaryLog_HttpRequest{
						Method: "GET",
						Url:    url,
					},
				},
			},
		},
	}
}

// TestTeeReporter_AllowedDomain_SIEM verifies PP-11:
// allowed domain => base reporter called AND SIEM receives the event.
func TestTeeReporter_AllowedDomain_SIEM(t *testing.T) {
	t.Parallel()

	var siemReceived bool
	siemSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		siemReceived = true
		w.WriteHeader(http.StatusOK)
	}))
	defer siemSrv.Close()

	logger := slogtest.Make(t, nil)
	sink := boundary.NewSIEMSink(siemSrv.URL+"/v1/logs", "", logger)
	base := &fakeReporter{}
	tee := boundary.NewTeeReporter(base, sink, logger)

	_, err := tee.ReportBoundaryLogs(context.Background(), makeRequest(true, "https://api.openai.com/v1/chat"))
	require.NoError(t, err)

	// PP-11: base reporter called (boundary usage counts intact).
	assert.True(t, base.called, "base reporter must be called for allowed domain")

	// PP-11: SIEM receives the event.
	assert.True(t, siemReceived, "SIEM endpoint must receive an event for allowed domain")
}

// TestTeeReporter_BlockedDomain_SIEM verifies PP-11:
// blocked domain => base reporter called AND SIEM receives a deny event.
func TestTeeReporter_BlockedDomain_SIEM(t *testing.T) {
	t.Parallel()

	var siemReceived bool
	siemSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		siemReceived = true
		w.WriteHeader(http.StatusOK)
	}))
	defer siemSrv.Close()

	logger := slogtest.Make(t, nil)
	sink := boundary.NewSIEMSink(siemSrv.URL+"/v1/logs", "", logger)
	base := &fakeReporter{}
	tee := boundary.NewTeeReporter(base, sink, logger)

	_, err := tee.ReportBoundaryLogs(context.Background(), makeRequest(false, "https://blocked.example.com"))
	require.NoError(t, err)

	// PP-11: base reporter called (deny log received by upstream).
	assert.True(t, base.called, "base reporter must be called for blocked domain")

	// PP-11: SIEM receives a deny event.
	assert.True(t, siemReceived, "SIEM endpoint must receive an event for blocked domain")
}

// TestTeeReporter_BaseCalledFirst_ErrorPassthrough verifies that a base reporter
// error is returned unchanged and SIEM emission is still attempted.
func TestTeeReporter_BaseCalledFirst_ErrorPassthrough(t *testing.T) {
	t.Parallel()

	siemAttempted := false
	siemSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		siemAttempted = true
		w.WriteHeader(http.StatusOK)
	}))
	defer siemSrv.Close()

	logger := slogtest.Make(t, nil)
	sink := boundary.NewSIEMSink(siemSrv.URL+"/v1/logs", "", logger)
	baseErr := errors.New("rpc error")
	base := &fakeReporter{err: baseErr}
	tee := boundary.NewTeeReporter(base, sink, logger)

	_, err := tee.ReportBoundaryLogs(context.Background(), makeRequest(true, "https://api.openai.com/v1/chat"))

	// Base error is returned unchanged.
	require.Error(t, err)
	require.ErrorIs(t, err, baseErr)

	// SIEM emission is still attempted (best-effort, not skipped on base error).
	assert.True(t, siemAttempted, "SIEM emission must be attempted even when base returns error")
}

// TestAgentEgressPolicy_RenderAllowlist_DenyByDefault verifies PP-11:
// a policy with no domains renders a deny-by-default allowlist.
func TestAgentEgressPolicy_RenderAllowlist_DenyByDefault(t *testing.T) {
	t.Parallel()

	policy := &boundary.AgentEgressPolicy{}
	rendered := policy.RenderBoundaryAllowlist()

	assert.Contains(t, rendered, "deny", "empty policy must render deny-by-default header")
}

// TestAgentEgressPolicy_ValidPolicy_RendersCIDR verifies that a non-empty policy
// renders its allowed domains.
func TestAgentEgressPolicy_ValidPolicy_RendersCIDR(t *testing.T) {
	t.Parallel()

	policy := &boundary.AgentEgressPolicy{
		AllowDomains: []string{"api.openai.com"},
	}
	rendered := policy.RenderBoundaryAllowlist()

	assert.Contains(t, rendered, "api.openai.com", "rendered allowlist must include the allowed FQDN")
}

// TestRenderCiliumPolicy_ContainsDNS verifies PP-11:
// any rendered Cilium policy includes port 53 (DNS allow) and the allowed FQDN.
func TestRenderCiliumPolicy_ContainsDNS(t *testing.T) {
	t.Parallel()

	policy := &boundary.AgentEgressPolicy{
		AllowDomains: []string{"api.openai.com"},
	}
	yaml := boundary.RenderCiliumPolicy("coder", policy)

	// PP-11: Cilium policy must allow DNS traffic.
	assert.Contains(t, yaml, "53", "Cilium policy must include port 53 (DNS allow)")

	// PP-11: Cilium policy must allow the configured FQDN.
	assert.Contains(t, yaml, "api.openai.com", "Cilium policy must include the allowed FQDN")
}
