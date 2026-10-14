package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"studioos/platform/internal/api"
	"studioos/platform/internal/auth"
	"studioos/platform/internal/blob"
	"studioos/platform/internal/config"
	"studioos/platform/internal/database"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/service"
	"studioos/platform/internal/webui"
)

const specFile = "openapi.json"

var errUsage = errors.New("usage: studioos serve | worker | migrate | openapi write | openapi check | llm ping | llm usage")

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	tuneGC()
	if err := run(context.Background(), logger, os.Args[1:]); err != nil {
		logger.Error("exit", "error", err)
		os.Exit(1)
	}
}

// tuneGC trades a little memory for much less garbage collection: in the load tests, 85% fewer collections
// and 4% more throughput for about 40 MB more. GOGC and GOMEMLIMIT in the environment still win.
func tuneGC() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(400)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(1 << 30)
	}
}

func run(ctx context.Context, logger *slog.Logger, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "serve":
		return serve(ctx, logger)
	case "worker":
		return worker(ctx, logger)
	case "migrate":
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		return database.Migrate(ctx, cfg.DatabaseURL, logger)
	case "openapi":
		return openapi(args[1:])
	case "llm":
		return llmCommand(ctx, logger, args[1:])
	}
	return errUsage
}

type app struct {
	cfg   config.Config
	pool  *pgxpool.Pool
	svc   *service.Service
	queue *river.Client[pgx.Tx]
}

// open builds what serve and worker share: the database, storage, Claude and the job queue client.
func open(ctx context.Context, logger *slog.Logger) (*app, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	if cfg.MigrateOnStart {
		if err := database.Migrate(ctx, cfg.DatabaseURL, logger); err != nil {
			return nil, err
		}
	}
	pool, err := database.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return nil, err
	}
	blobs, err := newBlobStore(ctx, cfg)
	if err != nil {
		pool.Close()
		return nil, err
	}
	claude, err := llm.New(llmConfig(cfg), pool, logger)
	if err != nil {
		pool.Close()
		return nil, err
	}
	queue, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Logger: logger})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("create job queue: %w", err)
	}
	svc := service.New(pool, service.WithBlobs(blobs), service.WithLLM(claude), service.WithJobs(queue))
	return &app{cfg: cfg, pool: pool, svc: svc, queue: queue}, nil
}

// startJobs works queued jobs until stop is called, which lets running jobs finish (up to the deadline);
// anything unfinished is picked up again after a restart.
func (a *app) startJobs(ctx context.Context, logger *slog.Logger) (stop func(), err error) {
	jobs, err := river.NewClient(riverpgxv5.New(a.pool), &river.Config{
		Logger:  logger,
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: a.cfg.JobConcurrency}},
		Workers: a.svc.Workers(),
	})
	if err != nil {
		return nil, fmt.Errorf("create job worker: %w", err)
	}
	if err := jobs.Start(ctx); err != nil {
		return nil, fmt.Errorf("start job worker: %w", err)
	}
	logger.Info("working background jobs", "concurrency", a.cfg.JobConcurrency)
	return func() {
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := jobs.Stop(stopCtx); err != nil {
			logger.Warn("stop job worker", "error", err)
		}
	}, nil
}

func serve(ctx context.Context, logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	a, err := open(ctx, logger)
	if err != nil {
		return err
	}
	defer a.pool.Close()
	if a.cfg.DebugAddr != "" {
		go serveDebug(ctx, a.cfg.DebugAddr, a.pool, logger)
	}
	if a.cfg.RunJobs {
		stopJobs, err := a.startJobs(ctx, logger)
		if err != nil {
			return err
		}
		defer stopJobs()
	}
	authenticator, err := newAuthenticator(ctx, a.cfg, a.svc, logger)
	if err != nil {
		return err
	}

	web, hasWeb := webui.Files()
	if !hasWeb {
		logger.Info("frontend not embedded; run the Vite dev server for the UI")
	}

	srv := &http.Server{
		Addr: a.cfg.HTTPAddr,
		Handler: api.NewHandler(api.Deps{
			Service: a.svc,
			Auth:    authenticator,
			DB:      a.pool,
			Logger:  logger,
			Docs:    a.cfg.Env == config.EnvDevelopment,
			Web:     web,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	shutdownErr := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		shutdownErr <- srv.Shutdown(shutdownCtx)
	}()

	logger.Info("listening", "addr", a.cfg.HTTPAddr, "env", a.cfg.Env)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-shutdownErr
}

// worker only works background jobs, so long model calls never share a machine's CPU with web requests.
func worker(ctx context.Context, logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	a, err := open(ctx, logger)
	if err != nil {
		return err
	}
	defer a.pool.Close()
	stopJobs, err := a.startJobs(ctx, logger)
	if err != nil {
		return err
	}
	<-ctx.Done()
	stopJobs()
	return nil
}

func newBlobStore(ctx context.Context, cfg config.Config) (blob.Store, error) {
	if cfg.StorageDriver == "dir" {
		return blob.NewDir(cfg.StorageDir)
	}
	s3, err := blob.NewS3(blob.S3Config{
		Endpoint: cfg.S3Endpoint, Region: cfg.S3Region, Bucket: cfg.S3Bucket,
		AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
	})
	if err != nil {
		return nil, err
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return s3, s3.Check(checkCtx)
}

func newAuthenticator(ctx context.Context, cfg config.Config, svc *service.Service, logger *slog.Logger) (auth.Authenticator, error) {
	if cfg.Env != config.EnvDevelopment {
		logger.Warn("single sign-on is not implemented yet; every /api request will be rejected")
		return auth.DenyAll{}, nil
	}
	actor, err := svc.EnsureDevUser(ctx, cfg.DevUserEmail)
	if err != nil {
		return nil, fmt.Errorf("ensure dev user: %w", err)
	}
	return &auth.Dev{Actor: actor, Lookup: svc.DevActor}, nil
}

func openapi(args []string) error {
	spec, err := json.MarshalIndent(api.Spec(), "", "  ")
	if err != nil {
		return fmt.Errorf("marshal openapi: %w", err)
	}
	spec = append(spec, '\n')
	if len(args) != 1 {
		return errUsage
	}
	switch args[0] {
	case "write":
		return os.WriteFile(specFile, spec, 0o600)
	case "check":
		current, err := os.ReadFile(specFile)
		if err != nil {
			return fmt.Errorf("read %s: %w", specFile, err)
		}
		if !bytes.Equal(bytes.ReplaceAll(current, []byte("\r\n"), []byte("\n")), spec) {
			return fmt.Errorf("%s is out of date: run just gen", specFile)
		}
		return nil
	}
	return errUsage
}
