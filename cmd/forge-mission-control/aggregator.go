package main

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// SubsystemStatus represents the health of one forge subsystem.
type SubsystemStatus struct {
	Name      string    `json:"name"`
	Status    string    `json:"status"` // "ok", "degraded", "unreachable"
	HealthURL string    `json:"health_url"`
	CheckedAt time.Time `json:"checked_at"`
	Details   string    `json:"details,omitempty"`
}

// AggregatedStatus holds the combined status of all subsystems.
type AggregatedStatus struct {
	Overall    string            `json:"overall"` // "healthy", "degraded", "critical"
	CheckedAt  time.Time         `json:"checked_at"`
	Subsystems []SubsystemStatus `json:"subsystems"`
}

// Aggregator polls forge subsystem health endpoints and computes overall status.
type Aggregator struct {
	subsystems []subsystemConfig
	client     *http.Client
	mu         sync.RWMutex
	last       *AggregatedStatus
}

type subsystemConfig struct {
	name      string
	healthURL string
}

// NewAggregator creates an Aggregator from environment variables.
// Each subsystem URL is read from FORGE_<SUBSYSTEM>_URL env vars.
func NewAggregator() *Aggregator {
	subsystems := []subsystemConfig{
		{name: "AI Gateway (S1)", healthURL: getEnvOrDefault("FORGE_AI_GATEWAY_HEALTH", "http://forge-ai-gateway:4000/health/liveliness")},
		{name: "Agent Firewall (S2)", healthURL: getEnvOrDefault("FORGE_BOUNDARY_PROXY_HEALTH", "http://localhost:8888/healthz")},
		{name: "Identity Bridge (S4)", healthURL: getEnvOrDefault("FORGE_IDENTITY_HEALTH", "")},
		{name: "SCIM Server (S4)", healthURL: getEnvOrDefault("FORGE_SCIM_HEALTH", "http://localhost:8443/healthz")},
		{name: "Audit Export (S5)", healthURL: getEnvOrDefault("FORGE_AUDIT_EXPORT_HEALTH", "http://localhost:8445/healthz")},
		{name: "Branding API (S7)", healthURL: getEnvOrDefault("FORGE_BRANDING_HEALTH", "http://localhost:8444/healthz")},
		{name: "Coder CE", healthURL: getEnvOrDefault("CODER_HEALTH_URL", "http://coder.coder.svc.cluster.local/healthz")},
	}
	return &Aggregator{
		subsystems: subsystems,
		client:     &http.Client{Timeout: 5 * time.Second},
	}
}

// Poll checks all subsystems and updates the cached status.
func (a *Aggregator) Poll(ctx context.Context) *AggregatedStatus {
	var wg sync.WaitGroup
	results := make([]SubsystemStatus, len(a.subsystems))

	for i, s := range a.subsystems {
		i, s := i, s
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = a.checkOne(ctx, s)
		}()
	}
	wg.Wait()

	overall := computeOverall(results)
	status := &AggregatedStatus{
		Overall:    overall,
		CheckedAt:  time.Now().UTC(),
		Subsystems: results,
	}

	a.mu.Lock()
	a.last = status
	a.mu.Unlock()

	return status
}

// Cached returns the last polled status without re-polling.
func (a *Aggregator) Cached() *AggregatedStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.last
}

func (a *Aggregator) checkOne(ctx context.Context, s subsystemConfig) SubsystemStatus {
	st := SubsystemStatus{
		Name:      s.name,
		HealthURL: s.healthURL,
		CheckedAt: time.Now().UTC(),
	}

	if s.healthURL == "" {
		st.Status = "unconfigured"
		st.Details = "health URL not set"
		return st
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.healthURL, nil)
	if err != nil {
		st.Status = "unreachable"
		st.Details = err.Error()
		return st
	}

	resp, err := a.client.Do(req)
	if err != nil {
		st.Status = "unreachable"
		st.Details = err.Error()
		return st
	}
	resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		st.Status = "ok"
	} else {
		st.Status = "degraded"
		st.Details = fmt.Sprintf("status %d", resp.StatusCode)
	}
	return st
}

func computeOverall(statuses []SubsystemStatus) string {
	unreachable := 0
	degraded := 0
	for _, s := range statuses {
		switch s.Status {
		case "unreachable":
			unreachable++
		case "degraded":
			degraded++
		}
	}
	if unreachable > 2 {
		return "critical"
	}
	if unreachable > 0 || degraded > 0 {
		return "degraded"
	}
	return "healthy"
}
