package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"studioos/platform/internal/auth"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/service"
	"studioos/platform/internal/webui"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	Service *service.Service
	Auth    auth.Authenticator
	DB      Pinger
	Logger  *slog.Logger
	Docs    bool
	Web     fs.FS
}

func NewHandler(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /up", health(d.DB))
	api := humago.NewWithPrefix(mux, "/api", humaConfig(d.Docs))
	api.UseMiddleware(requireActor(api, d.Auth, d.Service, d.Logger))
	register(api, d.Service)
	if d.Web != nil {
		mux.Handle("GET /", webui.Handler(d.Web))
	}
	return withRequestID(withRecover(d.Logger, withAccessLog(d.Logger, withUploadLimit(mux))))
}

func Spec() *huma.OpenAPI {
	api := humago.NewWithPrefix(http.NewServeMux(), "/api", humaConfig(false))
	register(api, &service.Service{})
	return api.OpenAPI()
}

func register(api huma.API, s *service.Service) {
	h := handlers{svc: s}
	h.registerClients(api)
	h.registerProjects(api)
	h.registerReference(api)
	h.registerUnits(api)
	h.registerBriefTemplates(api)
	h.registerUsage(api)
	h.registerDepartments(api)
	h.registerSpending(api)
	h.registerDocuments(api)
	h.registerChat(api)
	h.registerBriefChecks(api)
	h.registerAssistants(api)
}

type handlers struct {
	svc *service.Service
}

func humaConfig(docs bool) huma.Config {
	cfg := huma.DefaultConfig("Studio OS API", "0.1.0")
	cfg.CreateHooks = nil
	cfg.Servers = []*huma.Server{{URL: "/api"}}
	if !docs {
		cfg.DocsPath = ""
		cfg.OpenAPIPath = ""
		cfg.SchemasPath = ""
	}
	return cfg
}

// Activity tracking never blocks the request: a failed write is logged and the request continues.
func requireActor(api huma.API, a auth.Authenticator, svc *service.Service, logger *slog.Logger) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		actor, ok := a.Authenticate(ctx.Context(), ctx.Header)
		if !ok {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "authentication required")
			return
		}
		if err := svc.RecordActivity(ctx.Context(), actor.UserID); err != nil {
			id, _ := reqctx.RequestID(ctx.Context())
			logger.WarnContext(ctx.Context(), "record activity", "error", err, "user_id", actor.UserID, "request_id", id)
		}
		next(huma.WithContext(ctx, reqctx.WithActor(ctx.Context(), actor)))
	}
}

func health(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}
}
