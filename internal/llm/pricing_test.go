package llm_test

import (
	"testing"

	"github.com/shopspring/decimal"

	"studioos/platform/internal/llm"
)

func TestCost(t *testing.T) {
	mixed := llm.Usage{InputTokens: 1000, CacheWrite5mTokens: 2000, CacheWrite1hTokens: 3000, CacheReadTokens: 10_000, OutputTokens: 500}
	usOnly := mixed
	usOnly.InferenceGeo = "us"
	tests := []struct {
		name  string
		model string
		usage llm.Usage
		want  string
	}{
		{"sonnet million input", "claude-sonnet-5-5", llm.Usage{InputTokens: 1_000_000}, "2"},
		{"sonnet million output", "claude-sonnet-5-5", llm.Usage{OutputTokens: 1_000_000}, "10"},
		{"sonnet every category", "claude-sonnet-5-5", mixed, "0.026"},
		{"opus every category", "claude-opus-5-5", mixed, "0.05"},
		{"us-only inference costs 1.1x", "claude-sonnet-5-5", usOnly, "0.0286"},
		{"nothing used", "claude-sonnet-5-5", llm.Usage{}, "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := llm.Cost(tt.model, tt.usage)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(decimal.RequireFromString(tt.want)) {
				t.Errorf("cost = %s, want %s", got, tt.want)
			}
		})
	}
	if _, err := llm.Cost("claude-haiku-4-5", llm.Usage{}); err == nil {
		t.Error("a model without a price must be an error, never a free call")
	}
}
