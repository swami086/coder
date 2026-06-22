package boundary

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"cdr.dev/slog/v3"
)

// DecisionEvent carries the information emitted to SIEM for each boundary
// egress decision (allowed or denied).
type DecisionEvent struct {
	WorkspaceID string    `json:"workspace_id"`
	UserID      string    `json:"user_id"`
	Host        string    `json:"host"`
	Method      string    `json:"method"`
	Allowed     bool      `json:"allowed"`
	Timestamp   time.Time `json:"timestamp"`
}

// SIEMSink emits boundary DecisionEvents to OTLP and/or Wazuh endpoints.
// All methods are best-effort: transport errors are swallowed and logged.
type SIEMSink struct {
	otlpEndpoint  string
	wazuhEndpoint string
	client        *http.Client
	logger        slog.Logger
}

// NewSIEMSink constructs a SIEMSink. Empty endpoint strings disable that
// particular backend; an entirely unconfigured sink is a no-op.
func NewSIEMSink(otlpEndpoint, wazuhEndpoint string, logger slog.Logger) *SIEMSink {
	return &SIEMSink{
		otlpEndpoint:  otlpEndpoint,
		wazuhEndpoint: wazuhEndpoint,
		client:        &http.Client{Timeout: 5 * time.Second},
		logger:        logger.Named("forge.boundary.sink"),
	}
}

// Emit posts the event to configured backends. Errors are swallowed.
func (s *SIEMSink) Emit(ctx context.Context, event DecisionEvent) {
	if s.otlpEndpoint != "" {
		if err := s.post(ctx, s.otlpEndpoint+"/v1/logs", event); err != nil {
			s.logger.Warn(ctx, "otlp boundary sink error", slog.Error(err))
		}
	}
	if s.wazuhEndpoint != "" {
		if err := s.post(ctx, s.wazuhEndpoint+"/api/events", event); err != nil {
			s.logger.Warn(ctx, "wazuh boundary sink error", slog.Error(err))
		}
	}
}

func (s *SIEMSink) post(ctx context.Context, url string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("forge boundary sink: marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("forge boundary sink: new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("forge boundary sink: post: %w", err)
	}
	defer resp.Body.Close()
	return nil
}
