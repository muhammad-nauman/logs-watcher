package analyze

import (
	"testing"
	"time"

	"logs-watcher/internal/config"
	"logs-watcher/internal/state"
)

func TestBudgetManagerCanSpendAndAdd(t *testing.T) {
	s := &state.Store{Data: map[string]int64{}}
	cfg := config.AnalyzeConfig{
		DailyBudgetUSD: 1.0,
		Pricing: config.PricingConfig{
			InputPer1KUSD:  0.001,
			OutputPer1KUSD: 0.002,
		},
	}
	b := BudgetManager{Store: s, Cfg: cfg, Loc: time.UTC}
	if !b.CanSpend(0.5) {
		t.Fatalf("expected to allow first spend")
	}
	b.AddSpend(0.6)
	if b.CanSpend(0.5) {
		t.Fatalf("expected spend to be blocked after adding")
	}
}

func TestProjectedCostUSD(t *testing.T) {
	cfg := config.AnalyzeConfig{Pricing: config.PricingConfig{InputPer1KUSD: 0.001, OutputPer1KUSD: 0.002}}
	got := projectedCostUSD(cfg, 1000, 1000)
	if got != 0.003 {
		t.Fatalf("unexpected cost: got %f", got)
	}
}
