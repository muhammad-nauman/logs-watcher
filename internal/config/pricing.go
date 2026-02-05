package config

var DefaultPricing = map[string]PricingConfig{
	"gpt-4o-mini":       {InputPer1KUSD: 0.00015, OutputPer1KUSD: 0.00060},
	"gpt-4.1-mini":      {InputPer1KUSD: 0.00015, OutputPer1KUSD: 0.00060},
	"gpt-4.1":           {InputPer1KUSD: 0.00500, OutputPer1KUSD: 0.01500},
	"claude-3-5-sonnet": {InputPer1KUSD: 0.00300, OutputPer1KUSD: 0.01500},
	"claude-3-haiku":    {InputPer1KUSD: 0.00025, OutputPer1KUSD: 0.00125},
	"gemini-1.5-flash":  {InputPer1KUSD: 0.00035, OutputPer1KUSD: 0.00105},
	"gemini-1.5-pro":    {InputPer1KUSD: 0.00125, OutputPer1KUSD: 0.00375},
}

func PricingForModel(model string) (PricingConfig, bool) {
	p, ok := DefaultPricing[model]
	return p, ok
}
