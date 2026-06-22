// Package recorder provides Forge extensions to the aibridge recorder chain.
package recorder

import (
	"context"
	"os"
	"sync"

	"gopkg.in/yaml.v3"

	"cdr.dev/slog/v3"
)

// BudgetConfig holds per-user or default budget limits loaded from YAML.
// Format:
//
//	default_limit_usd: 10.00
//	users:
//	  user-uuid-1: 50.00
//	  user-uuid-2: 5.00
type BudgetConfig struct {
	DefaultLimitUSD float64            `yaml:"default_limit_usd"`
	Users           map[string]float64 `yaml:"users"`
}

// LoadBudgetConfig reads budget limits from a YAML file.
// Returns zero-value config (unlimited) if path is empty or file missing.
func LoadBudgetConfig(path string) (BudgetConfig, error) {
	if path == "" {
		return BudgetConfig{}, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec
	if os.IsNotExist(err) {
		return BudgetConfig{}, nil
	}
	if err != nil {
		return BudgetConfig{}, err
	}
	var cfg BudgetConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return BudgetConfig{}, err
	}
	return cfg, nil
}

// InMemoryBudgetSource is a BudgetSource backed by an in-memory spend map.
// Limits come from BudgetConfig. Spend is tracked per-initiator and resets
// when the process restarts.
type InMemoryBudgetSource struct {
	cfg    BudgetConfig
	mu     sync.RWMutex
	spent  map[string]float64
	logger slog.Logger
}

// NewInMemoryBudgetSource constructs an InMemoryBudgetSource from the given config.
func NewInMemoryBudgetSource(cfg BudgetConfig, logger slog.Logger) *InMemoryBudgetSource {
	return &InMemoryBudgetSource{
		cfg:    cfg,
		spent:  make(map[string]float64),
		logger: logger.Named("forge.budget.mem"),
	}
}

// BudgetFor implements BudgetSource.
func (s *InMemoryBudgetSource) BudgetFor(_ context.Context, initiatorID string) (BudgetInfo, error) {
	limit := s.cfg.DefaultLimitUSD
	if perUser, ok := s.cfg.Users[initiatorID]; ok {
		limit = perUser
	}
	s.mu.RLock()
	spent := s.spent[initiatorID]
	s.mu.RUnlock()
	return BudgetInfo{LimitUSD: limit, SpentUSD: spent}, nil
}

// AddSpend records additional spend for an initiator.
func (s *InMemoryBudgetSource) AddSpend(initiatorID string, usd float64) {
	s.mu.Lock()
	s.spent[initiatorID] += usd
	s.mu.Unlock()
}
