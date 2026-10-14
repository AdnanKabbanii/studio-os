package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/store"
)

const (
	MaxOutputTokens   = 128_000
	MaxCompleteTokens = 20_000
	defaultTimeout    = 10 * time.Minute
	countTimeout      = 10 * time.Second
)

var routeName = regexp.MustCompile(`^[a-z_]+(\.[a-z_]+)*$`)

type Config struct {
	APIKey      string
	BaseURL     string
	Model       string
	RouteModels map[string]string
	Timeout     time.Duration
	MaxRetries  int
}

type Client struct {
	api     anthropic.Client
	enabled bool
	db      store.DBTX
	logger  *slog.Logger
	model   string
	routes  map[string]string
	timeout time.Duration
}

func New(cfg Config, db store.DBTX, logger *slog.Logger) (*Client, error) {
	for _, m := range append([]string{cfg.Model}, slices.Collect(maps.Values(cfg.RouteModels))...) {
		if _, ok := prices[m]; !ok {
			return nil, fmt.Errorf("llm: no price for model %q; add it to pricing.go", m)
		}
	}
	for r := range cfg.RouteModels {
		if !routeName.MatchString(r) {
			return nil, fmt.Errorf("llm: invalid route name %q in route models", r)
		}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	opts := []option.RequestOption{
		option.WithoutEnvironmentDefaults(),
		option.WithAPIKey(cfg.APIKey),
		option.WithMaxRetries(cfg.MaxRetries),
	}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}
	return &Client{
		api:     anthropic.NewClient(opts...),
		enabled: cfg.APIKey != "",
		db:      db,
		logger:  logger,
		model:   cfg.Model,
		routes:  maps.Clone(cfg.RouteModels),
		timeout: timeout,
	}, nil
}

type Route struct {
	Name      string
	System    string
	Effort    domain.Effort
	MaxTokens int64
	Schema    map[string]any
}

func (r Route) promptHash() (string, error) {
	h := sha256.New()
	h.Write([]byte(r.System))
	if r.Schema != nil {
		schema, err := json.Marshal(r.Schema)
		if err != nil {
			return "", fmt.Errorf("%w: route %s schema: %w", ErrInvalidRequest, r.Name, err)
		}
		h.Write([]byte{0})
		h.Write(schema)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Turn struct {
	Role      Role
	Text      string
	Documents []Document
	Images    []Image
}

func UserTurn(text string, docs ...Document) Turn {
	return Turn{Role: RoleUser, Text: text, Documents: docs}
}

// Reference is stable material cached across calls (SOPs, templates); turn documents are untrusted input.
// CacheConversation also caches everything up to the last turn, so the next turn of a chat reads it back.
type Request struct {
	Route             Route
	Reference         []Document
	Turns             []Turn
	ProjectID         *uuid.UUID
	CacheConversation bool
}

// OutputTokens includes ThinkingTokens; both are billed at the output price.
// Estimated marks a stream that ended early: OutputTokens is counted from the text that arrived,
// and any thinking before it can't be seen.
type Usage struct {
	InputTokens        int64
	OutputTokens       int64
	ThinkingTokens     int64
	CacheWrite5mTokens int64
	CacheWrite1hTokens int64
	CacheReadTokens    int64
	InferenceGeo       string
	ServiceTier        string
	Estimated          bool
}

type Result struct {
	CallID     uuid.UUID
	Model      string
	Text       string
	Segments   []Segment
	StopReason string
	Usage      Usage
	CostUSD    decimal.Decimal
	Latency    time.Duration
	RequestID  string
}

func (c *Client) Complete(ctx context.Context, req Request) (Result, error) {
	return c.run(ctx, req, nil)
}

func (c *Client) Stream(ctx context.Context, req Request, onText func(string) error) (Result, error) {
	if onText == nil {
		return Result{}, fmt.Errorf("%w: Stream needs a text callback", ErrInvalidRequest)
	}
	return c.run(ctx, req, onText)
}

func (c *Client) run(ctx context.Context, req Request, onText func(string) error) (Result, error) {
	if !c.enabled {
		return Result{}, ErrNotConfigured
	}
	if err := req.validate(onText != nil); err != nil {
		return Result{}, err
	}
	hash, err := req.Route.promptHash()
	if err != nil {
		return Result{}, err
	}
	model := c.modelFor(req.Route.Name)
	params, docs := c.params(ctx, req, model)

	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	start := time.Now()
	var ex exchange
	if onText == nil {
		ex = c.send(callCtx, params)
	} else {
		ex = c.stream(callCtx, params, onText)
	}
	o := evaluate(ex, req.Route, model, docs)
	o.result.Latency = time.Since(start)
	if ex.endedEarly() {
		c.countPartialOutput(ctx, model, &o)
	}

	id, err := c.record(ctx, req, hash, model, o)
	if err != nil {
		return Result{}, fmt.Errorf("record llm call: %w", err)
	}
	o.result.CallID = id
	c.log(ctx, req.Route.Name, o)
	if o.err != nil {
		return o.result, o.err
	}
	return o.result, nil
}

func (c *Client) modelFor(route string) string {
	if m, ok := c.routes[route]; ok {
		return m
	}
	return c.model
}

func (r Request) validate(streaming bool) error {
	rt := r.Route
	switch {
	case !routeName.MatchString(rt.Name):
		return fmt.Errorf("%w: route name %q", ErrInvalidRequest, rt.Name)
	case !slices.Contains(domain.AllEfforts(), rt.Effort):
		return fmt.Errorf("%w: route %s effort %q", ErrInvalidRequest, rt.Name, rt.Effort)
	case strings.TrimSpace(rt.System) == "":
		return fmt.Errorf("%w: route %s has no system prompt", ErrInvalidRequest, rt.Name)
	case rt.MaxTokens <= 0 || rt.MaxTokens > MaxOutputTokens:
		return fmt.Errorf("%w: route %s max tokens %d", ErrInvalidRequest, rt.Name, rt.MaxTokens)
	case !streaming && rt.MaxTokens > MaxCompleteTokens:
		return fmt.Errorf("%w: route %s needs Stream above %d max tokens", ErrInvalidRequest, rt.Name, MaxCompleteTokens)
	case len(r.Turns) == 0:
		return fmt.Errorf("%w: no turns", ErrInvalidRequest)
	case r.Turns[0].Role != RoleUser:
		return fmt.Errorf("%w: the first turn must be the user's", ErrInvalidRequest)
	case r.Turns[len(r.Turns)-1].Role != RoleUser:
		return fmt.Errorf("%w: the last turn must be the user's; Sonnet 5.5 rejects prefill", ErrInvalidRequest)
	}
	breakpoints := 1
	for i, d := range r.Reference {
		if err := d.validate(); err != nil {
			return fmt.Errorf("%w: reference: %w", ErrInvalidRequest, err)
		}
		if d.CacheBreak && i < len(r.Reference)-1 {
			breakpoints++
		}
	}
	if r.CacheConversation {
		breakpoints++
	}
	if breakpoints > maxBreakpoints {
		return fmt.Errorf("%w: %d cache breakpoints, at most %d", ErrInvalidRequest, breakpoints, maxBreakpoints)
	}
	for i, t := range r.Turns {
		if err := t.validate(); err != nil {
			return fmt.Errorf("%w: turn %d: %w", ErrInvalidRequest, i, err)
		}
	}
	return nil
}

func (t Turn) validate() error {
	switch t.Role {
	case RoleUser:
	case RoleAssistant:
		if len(t.Documents) > 0 || len(t.Images) > 0 {
			return fmt.Errorf("assistant turns cannot carry documents or images")
		}
	default:
		return fmt.Errorf("unknown role %q", t.Role)
	}
	if strings.TrimSpace(t.Text) == "" && len(t.Documents) == 0 && len(t.Images) == 0 {
		return fmt.Errorf("empty turn")
	}
	for _, d := range t.Documents {
		if err := d.validate(); err != nil {
			return err
		}
	}
	for _, img := range t.Images {
		if err := img.validate(); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) log(ctx context.Context, route string, o outcome) {
	attrs := []any{
		"route", route,
		"model", o.result.Model,
		"call_id", o.result.CallID,
		"input_tokens", o.result.Usage.InputTokens,
		"output_tokens", o.result.Usage.OutputTokens,
		"cache_write_tokens", o.result.Usage.CacheWrite5mTokens + o.result.Usage.CacheWrite1hTokens,
		"cache_read_tokens", o.result.Usage.CacheReadTokens,
		"thinking_tokens", o.result.Usage.ThinkingTokens,
		"cost_usd", o.result.CostUSD.String(),
		"latency_ms", o.result.Latency.Milliseconds(),
		"anthropic_request_id", o.result.RequestID,
	}
	if id, ok := reqctx.RequestID(ctx); ok {
		attrs = append(attrs, "request_id", id)
	}
	if o.err != nil {
		c.logger.WarnContext(ctx, "claude call failed", append(attrs, "stop_reason", o.stop, "error_code", o.code, "error", o.err)...)
		return
	}
	c.logger.InfoContext(ctx, "claude call", append(attrs, "stop_reason", o.stop)...)
}
