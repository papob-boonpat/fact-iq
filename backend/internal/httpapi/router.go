// Package httpapi is the HTTP transport: routing, middleware and translation
// between requests and use cases. It contains no business rules.
package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"factiq/internal/domain"
	"factiq/internal/ratelimit"
	"factiq/internal/service"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// Services are the use cases exposed over HTTP.
type Services struct {
	Auth      *service.Auth
	Overview  *service.Overview
	Machines  *service.Machines
	Operators *service.Operators
	Quality   *service.Quality
	Reports   *service.Reports
	Admin     *service.Admin
}

// Options configures the router.
type Options struct {
	Services Services
	Tokens   TokenParser
	Session  SessionCookie
	// AllowedOrigins are exact origins (scheme://host[:port]) that may call the
	// API from a browser.
	AllowedOrigins []string
	// TrustedProxies may report the client address in X-Forwarded-For.
	TrustedProxies []netip.Prefix
	Logger         *slog.Logger
}

// NewRouter builds the complete HTTP handler.
func NewRouter(opts Options) (http.Handler, error) {
	h := &handlers{svc: opts.Services, session: opts.Session, logins: newLoginGuard(time.Now),
		// On-demand sync: 5 requests per user per 10 minutes.
		syncLimit: ratelimit.New(5, 10*time.Minute, 10000, time.Now)}
	crossOrigin, err := newCrossOriginProtection(opts.AllowedOrigins)
	if err != nil {
		return nil, err
	}

	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(resolveClient(opts.TrustedProxies)) // before the logger, which reports it
	r.Use(requestLogger(opts.Logger))
	r.Use(chimw.Recoverer)
	r.Use(securityHeaders)
	// CORS credentials stay off: other origins must not read responses obtained
	// with the session cookie, which only same-origin pages need.
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: opts.AllowedOrigins,
		AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type"},
		ExposedHeaders: []string{"Content-Disposition"},
		MaxAge:         300,
	}))
	r.Use(crossOrigin.Handler)

	r.Get("/health", h.health)
	r.Post("/api/v1/auth/login", h.login)
	r.Post("/api/v1/auth/logout", h.logout)

	r.Group(func(private chi.Router) {
		private.Use(authenticate(opts.Tokens, opts.Session))
		private.Get("/api/v1/auth/me", h.me)
		private.Get("/api/v1/m01/overview", h.overview)
		private.Get("/api/v1/m02/detail", h.machineDetail)
		private.Get("/api/v1/m03/comparison", h.comparison)
		private.Get("/api/v1/u01/operators", h.operators)
		private.Get("/api/v1/a01/issues", h.dataIssues)
		private.Get("/api/v1/a02/qc-status", h.qcStatus)
		private.Get("/api/v1/r01/report", h.report)
		private.With(requirePermission(domain.User.CanExport, "บัญชีนี้ไม่มีสิทธิ์ส่งออกรายงาน")).
			Get("/api/v1/r01/export", h.exportReport)

		// Sync: anyone signed in may ask for fresh data of a short range.
		private.Get("/api/v1/sync/status", h.syncStatus)
		private.Post("/api/v1/sync/requests", h.requestSync("ON_DEMAND"))

		// Administration: master data and manual syncs. Admin role only.
		private.Group(func(admin chi.Router) {
			admin.Use(requirePermission(domain.User.CanAdmin, "ต้องใช้บัญชีแอดมิน"))
			admin.Post("/api/v1/admin/sync", h.requestSync("MANUAL"))
			admin.Get("/api/v1/admin/machines", h.listMachines)
			admin.Put("/api/v1/admin/machines/{code}", h.saveMachine)
			admin.Get("/api/v1/admin/calendar", h.listCalendar)
			admin.Put("/api/v1/admin/calendar", h.saveCalendar)
			admin.Post("/api/v1/admin/calendar/import", h.importCalendar)
			admin.Get("/api/v1/admin/part-standards", h.listStandards)
			admin.Put("/api/v1/admin/part-standards", h.saveStandards)
			admin.Post("/api/v1/admin/part-standards/import", h.importStandards)
			admin.Get("/api/v1/admin/devices", h.listDevices)
			admin.Put("/api/v1/admin/devices", h.saveDevice)
			admin.Delete("/api/v1/admin/devices/{key}", h.deleteDevice)
		})
	})

	return r, nil
}

// newCrossOriginProtection rejects state-changing requests that a browser sends
// from another origin (CSRF). Safe methods pass, so GET routes must not change
// state. Requests from non-browser clients carry no origin and pass too.
func newCrossOriginProtection(trusted []string) (*http.CrossOriginProtection, error) {
	protection := http.NewCrossOriginProtection()
	for _, origin := range trusted {
		if err := protection.AddTrustedOrigin(origin); err != nil {
			return nil, fmt.Errorf("allowed origin %q (CORS_ORIGIN): %w", origin, err)
		}
	}
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "ไม่อนุญาตคำขอจากเว็บไซต์อื่น")
	}))
	return protection, nil
}
