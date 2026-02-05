package analyze

import (
	"fmt"
	"time"

	"logs-watcher/internal/config"
	"logs-watcher/internal/state"
)

type BudgetManager struct {
	Store *state.Store
	Cfg   config.AnalyzeConfig
	Loc   *time.Location
}

func (b BudgetManager) Enabled() bool {
	return b.Store != nil && b.Cfg.DailyBudgetUSD > 0
}

func (b BudgetManager) CanSpend(projectedUSD float64) bool {
	if !b.Enabled() {
		return true
	}
	return b.spentUSD()+projectedUSD <= b.Cfg.DailyBudgetUSD
}

func (b BudgetManager) AddSpend(usd float64) {
	if !b.Enabled() || usd <= 0 {
		return
	}
	key := b.keyForToday()
	current, _ := b.Store.Get(key)
	b.Store.Set(key, current+toMicros(usd))
	_ = b.Store.Save()
}

func (b BudgetManager) spentUSD() float64 {
	if !b.Enabled() {
		return 0
	}
	val, _ := b.Store.Get(b.keyForToday())
	return fromMicros(val)
}

func (b BudgetManager) keyForToday() string {
	loc := b.Loc
	if loc == nil {
		loc = time.UTC
	}
	return fmt.Sprintf("budget:%s", time.Now().In(loc).Format("2006-01-02"))
}

func projectedCostUSD(cfg config.AnalyzeConfig, inputTokens, outputTokens int) float64 {
	p := cfg.Pricing
	if p.InputPer1KUSD <= 0 || p.OutputPer1KUSD <= 0 {
		if d, ok := config.PricingForModel(cfg.Model); ok {
			p = d
		}
	}
	return (float64(inputTokens)/1000.0)*p.InputPer1KUSD + (float64(outputTokens)/1000.0)*p.OutputPer1KUSD
}

func toMicros(usd float64) int64 {
	if usd <= 0 {
		return 0
	}
	return int64(usd*1_000_000 + 0.5)
}

func fromMicros(v int64) float64 {
	return float64(v) / 1_000_000.0
}
