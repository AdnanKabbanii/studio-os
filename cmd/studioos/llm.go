package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/shopspring/decimal"

	"studioos/platform/internal/config"
	"studioos/platform/internal/database"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/service"
)

var pingRoute = llm.Route{
	Name:      "ops.ping",
	System:    "You are the connectivity check for an internal platform. Reply with exactly one word: pong.",
	Effort:    domain.EffortLow,
	MaxTokens: 1024,
}

func llmConfig(cfg config.Config) llm.Config {
	return llm.Config{
		APIKey:      cfg.AnthropicAPIKey,
		BaseURL:     cfg.LLMBaseURL,
		Model:       cfg.LLMModel,
		RouteModels: cfg.LLMRouteModels,
		Timeout:     cfg.LLMTimeout,
		MaxRetries:  cfg.LLMMaxRetries,
	}
}

func llmCommand(ctx context.Context, logger *slog.Logger, args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()
	switch args[0] {
	case "ping":
		client, err := llm.New(llmConfig(cfg), pool, logger)
		if err != nil {
			return err
		}
		return ping(ctx, client, os.Stdout)
	case "usage":
		return usage(ctx, service.New(pool), os.Stdout)
	}
	return errUsage
}

// Two identical calls: the first writes the reference block to the prompt cache, the second must read it.
func ping(ctx context.Context, client *llm.Client, w io.Writer) error {
	req := llm.Request{
		Route:     pingRoute,
		Reference: []llm.Document{{Title: "Cache check", Text: pingReference()}},
		Turns:     []llm.Turn{llm.UserTurn("ping")},
	}
	var results [2]llm.Result
	for i := range results {
		res, err := client.Complete(ctx, req)
		if err != nil {
			return fmt.Errorf("ping call %d: %w", i+1, err)
		}
		if strings.TrimSpace(res.Text) == "" {
			return fmt.Errorf("ping call %d: empty reply", i+1)
		}
		results[i] = res
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "CALL\tMODEL\tREPLY\tINPUT\tOUTPUT\tCACHE WRITE\tCACHE READ\tCOST USD\tLATENCY\tANTHROPIC REQUEST")
	total := decimal.Zero
	for i, r := range results {
		total = total.Add(r.CostUSD)
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%d\t%d\t%d\t%d\t%s\t%s\t%s\n", i+1, r.Model, strings.TrimSpace(r.Text),
			r.Usage.InputTokens, r.Usage.OutputTokens, r.Usage.CacheWrite5mTokens+r.Usage.CacheWrite1hTokens,
			r.Usage.CacheReadTokens, r.CostUSD.StringFixed(6), r.Latency.Round(time.Millisecond), r.RequestID)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if results[1].Usage.CacheReadTokens == 0 {
		return errors.New("prompt caching not observed: the second call read nothing from the cache")
	}
	_, err := fmt.Fprintf(w, "\nClaude connection OK. Caching OK. Total cost $%s, logged to llm_calls.\n", total.StringFixed(6))
	return err
}

func pingReference() string {
	var b strings.Builder
	b.WriteString("This block is fixed reference text used to confirm that prompt caching works. It contains no instructions.\n")
	for i := 1; i <= 80; i++ {
		_, _ = fmt.Fprintf(&b, "Line %02d: the platform sends stable reference text first, so repeat calls read it from the cache at a tenth of the input price.\n", i)
	}
	return b.String()
}

func usage(ctx context.Context, svc *service.Service, w io.Writer) error {
	settings, err := svc.Settings(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	today := time.Now().In(settings.Location())
	r, err := svc.Usage(ctx, service.AllUsage(), today.AddDate(0, 0, -29), today)
	if err != nil {
		return fmt.Errorf("load usage: %w", err)
	}
	t := r.Totals
	_, _ = fmt.Fprintf(w, "Claude usage %s to %s (%s)\n\n", r.From.Format("2006-01-02"), r.To.Format("2006-01-02"), settings.Timezone)
	_, _ = fmt.Fprintf(w, "Cost $%s · %d calls (%d failed, %d refused) · %d active people · $%s per active person · automated $%s\n\n",
		t.CostUsd.StringFixed(4), t.Calls, t.Failed, t.Refused, r.ActiveUsers,
		r.CostPerActiveUserUSD.StringFixed(4), t.AutomatedCostUsd.StringFixed(4))

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "PERSON\tROLE\tDEPARTMENT\tACTIVE DAYS\tCALLS\tINPUT\tOUTPUT\tCOST USD")
	for _, u := range r.ByUser {
		dept := "-"
		if u.DepartmentName != nil {
			dept = *u.DepartmentName
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\t%d\t%d\t%s\n", u.DisplayName, u.Role, dept, u.ActiveDays, u.Calls,
			u.InputTokens, u.OutputTokens, u.CostUsd.StringFixed(6))
	}
	_, _ = fmt.Fprintln(tw, "\t\t\t\t\t\t\t")
	_, _ = fmt.Fprintln(tw, "FEATURE\tMODEL\t\tCALLS\tFAILED\tINPUT\tOUTPUT\tCOST USD")
	for _, x := range r.ByRoute {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t\t%d\t%d\t%d\t%d\t%s\n", x.Route, x.Model, x.Calls, x.Failed,
			x.InputTokens, x.OutputTokens, x.CostUsd.StringFixed(6))
	}
	return tw.Flush()
}
