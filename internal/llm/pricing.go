package llm

import (
	"fmt"

	"github.com/shopspring/decimal"
)

type price struct {
	input, write5m, write1h, read, output decimal.Decimal
}

func usd(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// USD per million tokens, from platform.claude.com/docs/en/about-claude/pricing on 2026-10-02.
var prices = map[string]price{
	"claude-sonnet-5-5": {input: usd("2"), write5m: usd("2.50"), write1h: usd("4"), read: usd("0.20"), output: usd("10")},
	"claude-opus-5-5":   {input: usd("4"), write5m: usd("5"), write1h: usd("8"), read: usd("0.20"), output: usd("20")},
}

var (
	perMillion = decimal.NewFromInt(1_000_000)
	usOnlyRate = usd("1.1")
)

func Cost(model string, u Usage) (decimal.Decimal, error) {
	p, ok := prices[model]
	if !ok {
		return decimal.Zero, fmt.Errorf("no price for model %q", model)
	}
	total := p.input.Mul(decimal.NewFromInt(u.InputTokens)).
		Add(p.write5m.Mul(decimal.NewFromInt(u.CacheWrite5mTokens))).
		Add(p.write1h.Mul(decimal.NewFromInt(u.CacheWrite1hTokens))).
		Add(p.read.Mul(decimal.NewFromInt(u.CacheReadTokens))).
		Add(p.output.Mul(decimal.NewFromInt(u.OutputTokens))).
		Div(perMillion)
	if u.InferenceGeo == "us" {
		total = total.Mul(usOnlyRate)
	}
	return total.Round(6), nil
}
