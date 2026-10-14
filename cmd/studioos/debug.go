package main

import (
	"context"
	"errors"
	"expvar"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"runtime"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// serveDebug serves Go's profiles and runtime statistics (memory, GC, goroutines) on its own loopback
// listener, never on the public one; config refuses any other address.
func serveDebug(ctx context.Context, addr string, pool *pgxpool.Pool, logger *slog.Logger) {
	expvar.Publish("goroutines", expvar.Func(func() any { return runtime.NumGoroutine() }))
	// A request that waits for a database connection shows up as empty_acquires and acquire_wait_ms.
	expvar.Publish("db", expvar.Func(func() any {
		st := pool.Stat()
		return map[string]any{
			"max_conns": st.MaxConns(), "total_conns": st.TotalConns(), "idle_conns": st.IdleConns(),
			"acquires": st.AcquireCount(), "empty_acquires": st.EmptyAcquireCount(),
			"acquire_wait_ms": st.EmptyAcquireWaitTime().Milliseconds(),
		}
	}))
	mux := http.NewServeMux()
	mux.Handle("/debug/vars", expvar.Handler())
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	logger.Info("debug endpoints", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Warn("debug server stopped", "error", err)
	}
}
