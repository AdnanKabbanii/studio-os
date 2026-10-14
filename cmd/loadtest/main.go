// Command loadtest measures the platform under load without calling Anthropic: a fake Claude, a seeder for
// a separate load-test database, and a load generator. It is a development tool and isn't shipped.
//
//	loadtest fake-claude [-addr 127.0.0.1:9099]
//	loadtest seed -db postgres://…/studioos_load
//	loadtest run -scenario reads|usage|chat|brief|mixed -c 50 -d 30s
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
)

var errUsage = errors.New("usage: loadtest fake-claude | seed | run")

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := dispatch(ctx, logger, os.Args[1:]); err != nil {
		logger.Error("loadtest", "error", err)
		stop()
		os.Exit(1)
	}
}

func dispatch(ctx context.Context, logger *slog.Logger, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "fake-claude":
		return fakeClaude(args[1:], logger)
	case "seed":
		return seed(ctx, args[1:], logger)
	case "run":
		return run(ctx, args[1:])
	}
	return errUsage
}
