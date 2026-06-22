package recorder

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"cdr.dev/slog/v3"
	aibrecorder "github.com/coder/coder/v2/aibridge/recorder"
)

// AtomicSink posts LLM interception events to an Atomic provenance endpoint.
// Transport errors are swallowed (best-effort).
type AtomicSink struct {
	url    string
	client *http.Client
	logger slog.Logger
}

// NewAtomicSink constructs an AtomicSink. When url is empty all calls are no-ops.
func NewAtomicSink(url string, logger slog.Logger) *AtomicSink {
	return &AtomicSink{
		url:    url,
		client: &http.Client{Timeout: 5 * time.Second},
		logger: logger.Named("forge.atomic"),
	}
}

type atomicPayload struct {
	User      string    `json:"user"`
	Model     string    `json:"model"`
	Provider  string    `json:"provider"`
	StartedAt time.Time `json:"started_at"`
}

// EmitInterception posts the interception to the Atomic endpoint.
func (s *AtomicSink) EmitInterception(ctx context.Context, rec *aibrecorder.InterceptionRecord) error {
	if s.url == "" {
		return nil
	}
	payload := atomicPayload{
		User:      rec.InitiatorID,
		Model:     rec.Model,
		Provider:  rec.Provider,
		StartedAt: rec.StartedAt,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("forge atomic sink: marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url+"/api/v1/interceptions", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("forge atomic sink: new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("forge atomic sink: post: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("forge atomic sink: unexpected status %d", resp.StatusCode)
	}
	return nil
}

// EmitToken is a no-op for the atomic sink (tokens are not provenance events).
func (s *AtomicSink) EmitToken(_ context.Context, _ *aibrecorder.TokenUsageRecord) error {
	return nil
}

// OTelSink emits OTLP-compatible counters to an OpenTelemetry collector over HTTP.
// Transport errors are swallowed (best-effort). This is a lightweight implementation
// that does not import the full OTel SDK to avoid version conflicts.
type OTelSink struct {
	endpoint string
	client   *http.Client
	logger   slog.Logger
}

// NewOTelSink constructs an OTelSink. When endpoint is empty all calls are no-ops.
func NewOTelSink(endpoint string, logger slog.Logger) *OTelSink {
	return &OTelSink{
		endpoint: endpoint,
		client:   &http.Client{Timeout: 5 * time.Second},
		logger:   logger.Named("forge.otel"),
	}
}

// EmitInterception increments the forge_ai_interceptions_total counter.
func (s *OTelSink) EmitInterception(ctx context.Context, rec *aibrecorder.InterceptionRecord) error {
	if s.endpoint == "" {
		return nil
	}
	return s.post(ctx, map[string]any{
		"metric": "forge_ai_interceptions_total",
		"labels": map[string]string{
			"provider": rec.Provider,
			"model":    rec.Model,
		},
		"value": 1,
	})
}

// EmitToken records input/output token counts.
func (s *OTelSink) EmitToken(ctx context.Context, rec *aibrecorder.TokenUsageRecord) error {
	if s.endpoint == "" {
		return nil
	}
	return s.post(ctx, map[string]any{
		"metric":        "forge_ai_tokens_total",
		"input_tokens":  rec.Input,
		"output_tokens": rec.Output,
	})
}

func (s *OTelSink) post(ctx context.Context, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("forge otel sink: marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint+"/v1/metrics", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("forge otel sink: new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("forge otel sink: post: %w", err)
	}
	defer resp.Body.Close()
	return nil
}

// MultiSink fans out to multiple Sink implementations. All errors are swallowed
// after logging.
type MultiSink struct {
	sinks  []Sink
	logger slog.Logger
}

// NewMultiSink constructs a MultiSink.
func NewMultiSink(logger slog.Logger, sinks ...Sink) *MultiSink {
	return &MultiSink{sinks: sinks, logger: logger.Named("forge.multisink")}
}

func (m *MultiSink) EmitInterception(ctx context.Context, rec *aibrecorder.InterceptionRecord) error {
	for _, s := range m.sinks {
		if err := s.EmitInterception(ctx, rec); err != nil {
			m.logger.Warn(ctx, "sink error", slog.Error(err))
		}
	}
	return nil
}

func (m *MultiSink) EmitToken(ctx context.Context, rec *aibrecorder.TokenUsageRecord) error {
	for _, s := range m.sinks {
		if err := s.EmitToken(ctx, rec); err != nil {
			m.logger.Warn(ctx, "sink error", slog.Error(err))
		}
	}
	return nil
}
