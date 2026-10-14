package llm

import (
	"context"
	"time"

	"github.com/google/uuid"

	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/store"
)

// Recording outlives a cancelled request: the call happened and may have been billed.
func (c *Client) record(ctx context.Context, req Request, hash, model string, o outcome) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	effort := req.Route.Effort
	u := o.result.Usage
	p := store.InsertLLMCallParams{
		Route:              req.Route.Name,
		Model:              model,
		Effort:             &effort,
		PromptHash:         hash,
		InputTokens:        u.InputTokens,
		OutputTokens:       u.OutputTokens,
		ThinkingTokens:     u.ThinkingTokens,
		CacheWrite5mTokens: u.CacheWrite5mTokens,
		CacheWrite1hTokens: u.CacheWrite1hTokens,
		CacheReadTokens:    u.CacheReadTokens,
		CostUsd:            o.result.CostUSD,
		LatencyMs:          o.result.Latency.Milliseconds(),
		StopReason:         optional(o.stop),
		RefusalCategory:    optional(o.refusal),
		ErrorCode:          optional(string(o.code)),
		InferenceGeo:       optional(u.InferenceGeo),
		ServiceTier:        optional(u.ServiceTier),
		AnthropicRequestID: optional(o.result.RequestID),
		UsageEstimated:     u.Estimated,
		ProjectID:          req.ProjectID,
	}
	if actor, ok := reqctx.Actor(ctx); ok {
		p.ActorID = &actor.UserID
	}
	if id, ok := reqctx.RequestID(ctx); ok {
		p.RequestID = &id
	}
	return store.New(c.db).InsertLLMCall(ctx, p)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
