// Package server wires routes onto a chi mux. Single binary serves four
// surfaces, distinguished by path prefix (host-based split is a future
// optimisation):
//
//   - /v1/*            OpenAI-compatible gateway
//   - /anthropic/v1/*  Anthropic-compatible gateway
//   - /api/*           Dashboard REST (session cookie)
//   - /api/admin/*     Admin REST (role=admin)
//   - /webhooks/*      Inbound webhooks (HMAC verified)
//   - /healthz, /readyz
package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/ai-gateway/backend/internal/auth"
	"github.com/ai-gateway/backend/internal/config"
	"github.com/ai-gateway/backend/internal/crypto"
	"github.com/ai-gateway/backend/internal/gateway"
	"github.com/ai-gateway/backend/internal/handlers"
	"github.com/ai-gateway/backend/internal/middleware"
	"github.com/ai-gateway/backend/internal/paymenku"
	"github.com/ai-gateway/backend/internal/promo"
	"github.com/ai-gateway/backend/internal/ratelimit"
	"github.com/ai-gateway/backend/internal/referral"
	"github.com/ai-gateway/backend/internal/store"
	"github.com/ai-gateway/backend/internal/topup"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Deps holds the shared dependencies routes need.
type Deps struct {
	Cfg    *config.Config
	Logger *slog.Logger
	DB     *pgxpool.Pool
	Redis  *redis.Client
}

// New builds the chi router with all middleware and routes mounted.
func New(d *Deps) http.Handler {
	st := store.New(d.DB)
	authSvc := auth.New(st, time.Duration(d.Cfg.SessionTTLHours)*time.Hour)
	googleClient := auth.NewGoogle(auth.GoogleConfig{
		ClientID:     d.Cfg.GoogleOAuthClientID,
		ClientSecret: d.Cfg.GoogleOAuthClientSecret,
		RedirectURL:  d.Cfg.GoogleOAuthRedirectURL,
	}, d.Redis)
	cookie := handlers.CookieFromConfig(d.Cfg)

	paymenkuClient := paymenku.New(d.Cfg.PaymenkuBaseURL, d.Cfg.PaymenkuAPIKey)
	promoSvc := promo.New(st)
	referralSvc := referral.New(st)
	topupSvc := topup.New(st, paymenkuClient, promoSvc, referralSvc)
	topupSvc.Logger = d.Logger
	topupSvc.ReturnURL = d.Cfg.PublicDashboardURL + "/billing"

	authH := &handlers.AuthHandlers{
		Cfg:          d.Cfg,
		Svc:          authSvc,
		Promo:        promoSvc,
		Referral:     referralSvc,
		Logger:       d.Logger,
		Google:       googleClient,
		Cookie:       cookie,
		DashboardURL: d.Cfg.PublicDashboardURL,
	}
	keyH := &handlers.APIKeyHandlers{Store: st}
	walletH := &handlers.WalletHandlers{Store: st}
	topupH := &handlers.TopupHandlers{
		Svc:       topupSvc,
		Paymenku:  paymenkuClient,
		Promo:     promoSvc,
		Store:     st,
		ReturnURL: d.Cfg.PublicDashboardURL + "/billing",
	}
	promoH := &handlers.PromoHandlers{Svc: promoSvc}
	usageH := &handlers.UsageHandlers{Store: st}
	modelsH := &handlers.ModelsHandlers{Store: st}
	referralH := &handlers.ReferralHandlers{Store: st}
	adminH := &handlers.AdminHandlers{Store: st}
	webhookH := &handlers.WebhookHandlers{
		Svc:           topupSvc,
		Store:         st,
		WebhookSecret: d.Cfg.PaymenkuWebhookSecret,
	}

	// Gateway engine + middleware.
	masterKey, _ := crypto.LoadMasterKey(d.Cfg.MasterKey)
	gwEngine := gateway.NewEngine(st, masterKey)
	gwAuth := gateway.AuthMiddleware(st)
	gwRateLimit := ratelimit.FixedWindowMiddleware(d.Redis, 60) // 60 req/min default per key

	requireSession := auth.RequireSession(authSvc, cookie.Name)
	requireAdmin := auth.RequireAdmin(authSvc, cookie.Name)

	r := chi.NewRouter()

	// Base middleware order: requestID -> recover -> logger -> chi RealIP/StripSlashes.
	r.Use(middleware.RequestID)
	r.Use(middleware.Recover(d.Logger))
	r.Use(middleware.Logger(d.Logger))
	r.Use(chimw.RealIP)
	r.Use(chimw.StripSlashes)

	dashboardCORS := cors.Handler(cors.Options{
		AllowedOrigins:   []string{d.Cfg.PublicDashboardURL},
		AllowedMethods:   []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", "X-Request-Id"},
		AllowCredentials: true,
		MaxAge:           300,
	})
	gatewayCORS := cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", "X-Api-Key", "Anthropic-Version"},
		AllowCredentials: false,
		MaxAge:           300,
	})

	// Health & readiness.
	r.Get("/healthz", healthz)
	r.Get("/readyz", readyz(d))

	// Gateway surfaces.
	r.Group(func(r chi.Router) {
		r.Use(gatewayCORS)
		r.Route("/v1", func(r chi.Router) {
			r.Use(gwAuth)
			r.Use(gwRateLimit)
			r.Get("/models", gwEngine.HandleListModels)
			r.Post("/chat/completions", gwEngine.HandleChatCompletions)
			r.Post("/completions", notImplemented("legacy completions — not implemented"))
			r.Post("/embeddings", gwEngine.HandleEmbeddings)
			r.Post("/messages", gwEngine.HandleAnthropicMessages)
		})
		r.Route("/anthropic/v1", func(r chi.Router) {
			r.Use(gwAuth)
			r.Use(gwRateLimit)
			r.Post("/messages", gwEngine.HandleAnthropicMessages)
		})
	})

	// Webhooks (M3).
	r.Post("/webhooks/paymenku", webhookH.Paymenku)

	// Dashboard REST.
	r.Group(func(r chi.Router) {
		r.Use(dashboardCORS)
		r.Route("/api", func(r chi.Router) {
			// Public auth endpoints.
			r.Post("/auth/register", authH.Register)
			r.Post("/auth/login", authH.Login)
			r.Post("/auth/logout", authH.Logout)
			r.Get("/auth/google", authH.GoogleStart)
			r.Get("/auth/google/callback", authH.GoogleCallback)
			r.Post("/auth/forgot", notImplemented("auth: forgot"))
			r.Post("/auth/reset", notImplemented("auth: reset"))
			r.Post("/auth/verify", notImplemented("auth: verify email"))

			// Session-protected.
			r.Group(func(r chi.Router) {
				r.Use(requireSession)
				r.Get("/me", authH.Me)
				r.Get("/api-keys", keyH.List)
				r.Post("/api-keys", keyH.Create)
				r.Delete("/api-keys/{id}", keyH.Revoke)

				r.Get("/wallet", walletH.Get)
				r.Get("/wallet/ledger", walletH.Ledger)

				r.Get("/topup/channels", topupH.Channels)
				r.Post("/topup", topupH.Create)
				r.Get("/topup/{id}", topupH.Get)
				r.Get("/topup", topupH.List)

				r.Post("/promo/validate", promoH.Validate)

				r.Get("/usage", usageH.Rollup)
				r.Get("/usage/logs", usageH.Logs)
				r.Get("/models", modelsH.List)
				r.Get("/referral", referralH.Info)
				r.Get("/referral/events", referralH.Events)
			})

			// Admin (M6).
			r.Group(func(r chi.Router) {
				r.Use(requireAdmin)
				r.Route("/admin", func(r chi.Router) {
					r.Get("/stats", adminH.Stats)
					r.Get("/users", adminH.Users)
					r.Get("/topups", notImplemented("admin topups"))
					r.Get("/providers", notImplemented("admin providers"))
					r.Get("/models", notImplemented("admin models"))
					r.Get("/pricing", adminH.PricingGet)
					r.Patch("/pricing", adminH.PricingPatch)
					r.Get("/promo-codes", adminH.PromoList)
					r.Post("/promo-codes", adminH.PromoCreate)
					r.Get("/referral", adminH.ReferralGet)
					r.Patch("/referral", adminH.ReferralPatch)
					r.Get("/referral/events", adminH.ReferralEvents)
					r.Post("/referral/events/{id}/revert", adminH.ReferralRevert)
				})
			})
		})
	})

	return r
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func readyz(d *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		out := map[string]string{"status": "ok"}
		status := http.StatusOK

		if err := d.DB.Ping(ctx); err != nil {
			out["postgres"] = "down: " + err.Error()
			out["status"] = "degraded"
			status = http.StatusServiceUnavailable
		} else {
			out["postgres"] = "up"
		}
		if err := d.Redis.Ping(ctx).Err(); err != nil {
			out["redis"] = "down: " + err.Error()
			out["status"] = "degraded"
			status = http.StatusServiceUnavailable
		} else {
			out["redis"] = "up"
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(out)
	}
}

func notImplemented(label string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotImplemented)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    "not_implemented",
				"message": label + " — not yet implemented",
			},
		})
	}
}
