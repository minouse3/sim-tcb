package handler

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/auth"
	"sim-tcb/internal/config"
	"sim-tcb/internal/service"
	"sim-tcb/web"
)

func NewRouter(cfg config.Config, pool *pgxpool.Pool, sessions *scs.SessionManager) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(requestLogger(cfg.TrustProxy))
	r.Use(auth.SecurityHeaders)
	r.Use(auth.CSRF())

	// Healthcheck endpoint for Docker/Dokploy probes (bypass session store)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Embedded static assets (CSS, images, vendored HTMX and Alpine CSP)
	staticSub, err := fs.Sub(web.StaticFS, "static")
	if err != nil {
		panic("failed to load embedded static assets: " + err.Error())
	}
	faviconBytes, err := fs.ReadFile(staticSub, "img/favicon.ico")
	if err != nil {
		panic("failed to load embedded favicon: " + err.Error())
	}
	r.Get("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(faviconBytes)
	})
	fileServer := http.FileServer(http.FS(staticSub))
	r.Handle("/static/*", http.StripPrefix("/static/", cacheStatic(cfg.AppEnv, fileServer)))

	authService := service.NewAuthService(pool)
	dashboardService := service.NewDashboardService(pool)
	authHandler := NewAuthHandler(authService, sessions)
	dashboardHandler := NewDashboardHandler(dashboardService, sessions)
	itemHandler := NewItemHandler(service.NewItemService(pool), sessions)
	masterHandler := NewMasterHandler(service.NewMasterService(pool), sessions)
	restockHandler := NewRestockHandler(service.NewRestockService(pool), sessions)
	reportHandler := NewReportHandler(service.NewReportService(pool))

	r.Group(func(sr chi.Router) {
		sr.Use(sessions.LoadAndSave)

		sr.Get("/", func(w http.ResponseWriter, r *http.Request) {
			if _, ok := auth.OwnerID(r.Context(), sessions); ok {
				http.Redirect(w, r, "/dasbor", http.StatusSeeOther)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		})

		sr.Get("/login", authHandler.ShowLogin)
		sr.With(auth.LoginRateLimit(cfg.TrustProxy, authHandler.LoginRateLimited)).
			Post("/login", authHandler.SubmitLogin)

		sr.Group(func(pr chi.Router) {
			pr.Use(auth.RequireAuth(sessions))

			pr.Post("/logout", authHandler.Logout)
			pr.Get("/pengaturan/sandi", authHandler.ShowChangePassword)
			pr.Post("/pengaturan/sandi", authHandler.SubmitChangePassword)

			pr.Get("/dasbor", dashboardHandler.Show)

			pr.Group(func(inventory chi.Router) {
				inventory.Use(inventoryNoStore)
				inventory.Get("/barang", itemHandler.List)
				inventory.Get("/barang/tambah", itemHandler.ShowForm)
				inventory.Post("/barang", itemHandler.Save)
				inventory.Get("/barang/{id}/ubah", itemHandler.ShowForm)
				inventory.Put("/barang/{id}", itemHandler.Save)
				inventory.Post("/barang/{id}/ubah", itemHandler.Save)
				inventory.Get("/barang/{id}/nonaktifkan", itemHandler.ShowDeactivate)
				inventory.Delete("/barang/{id}", itemHandler.Deactivate)
				inventory.Post("/barang/{id}/nonaktifkan", itemHandler.Deactivate)
				inventory.Get("/barang/{id}/ubah-stok", itemHandler.ShowQuickUpdate)
				inventory.Post("/barang/{id}/ubah-stok", itemHandler.QuickUpdate)
				inventory.Get("/barang/{id}/riwayat", itemHandler.History)
			})

			restockHandler.RegisterRoutes(pr)

			pr.Group(func(reports chi.Router) {
				reports.Use(inventoryNoStore)
				reports.Get("/laporan", reportHandler.Index)
				reports.Get("/laporan/stok/pdf", reportHandler.StockPDF)
				reports.Get("/laporan/stok/excel", reportHandler.StockExcel)
				reports.Get("/laporan/restock/{id}/pdf", reportHandler.RestockPDF)
				reports.Get("/laporan/rekap/pdf", reportHandler.CategoryRecapPDF)
				reports.Get("/laporan/rekap/excel", reportHandler.CategoryRecapExcel)
			})

			masterHandler.RegisterRoutes(pr)
		})
	})

	return r
}

func cacheStatic(appEnv string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if appEnv == "development" {
			w.Header().Set("Cache-Control", "no-cache")
		} else if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		next.ServeHTTP(w, r)
	})
}

func requestLogger(trustProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			slog.Info("http_request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"duration_ms", time.Since(start).Milliseconds(),
				"client_ip", auth.ExtractClientIP(r, trustProxy),
			)
		})
	}
}
