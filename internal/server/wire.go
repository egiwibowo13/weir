package server

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/egiwibowo13/weir/internal/gateway"
	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/connect"
	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/modules/reporting"
	"github.com/egiwibowo13/weir/internal/modules/settings"
	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
)

// Deps holds the platform handles shared by all modules.
type Deps struct {
	DB     *db.DB
	Cache  *cache.Client
	Crypto *crypto.Cipher
	Clock  clock.Clock
	Logger *slog.Logger
	NER    config.NER        // the zero value leaves the NER service off
	Tracer *telemetry.Tracer // nil records no spans
	// RetentionDays of audit events. Zero keeps everything.
	RetentionDays int
	Registry      prometheus.Registerer // may be nil
}

// App is the wired application.
type App struct {
	// Audit writes the audit trail until its context ends.
	Audit func(context.Context)
	// Usage writes the usage counts until its context ends.
	Usage func(context.Context)
	// PrepareAudit creates the audit partitions that are due.
	PrepareAudit func(context.Context) error
	// Admin serves the admin API.
	Admin http.Handler
	// Settings applies weir.yaml at startup.
	Settings settings.Service
	// Identity starts the first admin setup.
	Identity identity.Service
	// Apps checks API keys.
	Apps apps.Service
	// Privacy serves the standalone privacy API under /privacy/v1.
	Privacy func(chi.Router)
	// Policies reloads published policies until its context ends.
	Policies func(context.Context)
	// SettingsChanges reloads what depends on the settings when another instance
	// changes one, until its context ends.
	SettingsChanges func(context.Context)
	// Gateway serves the data plane under /v1.
	Gateway *gateway.Gateway
	// Health checks the providers until its context ends.
	Health func(context.Context)
}

// Wire builds every module.
func Wire(d Deps) App {
	auditMod := audit.New(audit.Deps{
		DB: d.DB, Clock: d.Clock, RetentionDays: d.RetentionDays, Logger: d.Logger, Registry: d.Registry,
	})
	identityMod := identity.New(identity.Deps{DB: d.DB, Cache: d.Cache, Crypto: d.Crypto, Clock: d.Clock, Audit: auditMod.Writer(), Logger: d.Logger})
	catalogMod := catalog.New(catalog.Deps{DB: d.DB, Cache: d.Cache, Crypto: d.Crypto, Clock: d.Clock, Audit: auditMod.Writer(), Logger: d.Logger})
	privacyMod := privacy.New(privacy.Deps{DB: d.DB, Clock: d.Clock, Audit: auditMod.Writer(), NER: d.NER, Logger: d.Logger})
	reportingMod := reporting.New(reporting.Deps{DB: d.DB, Clock: d.Clock, Classifier: privacyMod.Service(), Logger: d.Logger})
	policyMod := policy.New(policy.Deps{DB: d.DB, Cache: d.Cache, Clock: d.Clock, Audit: auditMod.Writer(), Catalog: catalogMod.Service(), Privacy: privacyMod.Service(), Traffic: reportingMod.Service(), Logger: d.Logger})
	settingsMod := settings.New(settings.Deps{DB: d.DB, Cache: d.Cache, Clock: d.Clock, Audit: auditMod.Writer(), Catalog: catalogMod.Service(), Policy: policyMod.Service(), Logger: d.Logger})
	privacyMod.UsePacks(settingsMod.Service())
	auditMod.UseRetention(settingsMod.Service())
	// A change in the dashboard applies at once, without a restart: the detectors
	// are rebuilt and the retention is applied.
	logger := d.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	settingsMod.OnChange(func(ctx context.Context) {
		if err := privacyMod.Reload(ctx); err != nil {
			logger.WarnContext(ctx, "detector settings could not be reloaded", slog.String("error", err.Error()))
		}
		if err := auditMod.Maintain(ctx); err != nil {
			logger.WarnContext(ctx, "audit retention could not be applied", slog.String("error", err.Error()))
		}
	})
	appsMod := apps.New(apps.Deps{DB: d.DB, Cache: d.Cache, Crypto: d.Crypto, Clock: d.Clock, Audit: auditMod.Writer(), Identity: identityMod.Service(), Projects: settingsMod.Service(), Logger: d.Logger})
	policyMod.UseApps(appsMod.Service())
	catalogMod.UseApplications(appsMod)
	connectMod := connect.New(connect.Deps{Catalog: catalogMod.Service(), Apps: appsMod.Service(), Logger: d.Logger})
	appsMod.UseCleaner(connectMod.Service())
	usageMod := usage.New(usage.Deps{DB: d.DB, Cache: d.Cache, Clock: d.Clock, Audit: auditMod.Writer(), Apps: appsMod.Service(), Zoner: settingsMod.Service(), Logger: d.Logger})
	reportingMod.UseBudgets(usageMod.Service())
	catalogMod.UseTraffic(reportingMod.Service())
	privacyMod.UseHits(reportingMod.Service())
	auditMod.UseDirectory(directory{apps: appsMod.Service(), identity: identityMod.Service(), catalog: catalogMod.Service()})

	r := chi.NewRouter()
	r.Route("/admin/v1", func(r chi.Router) {
		identityMod.PublicRoutes(r)
		r.Group(func(r chi.Router) {
			r.Use(identityMod.Service().RequireAdmin)
			auditMod.Routes(r)
			identityMod.Routes(r)
			appsMod.Routes(r)
			catalogMod.Routes(r)
			connectMod.Routes(r)
			privacyMod.Routes(r)
			policyMod.Routes(r)
			settingsMod.Routes(r)
			usageMod.Routes(r)
			reportingMod.Routes(r)
		})
	})
	return App{
		Admin: r, Settings: settingsMod.Service(), Identity: identityMod.Service(), Apps: appsMod.Service(),
		Health:   catalogMod.Monitor(usageMod.Service()),
		Policies: policyMod.Listen, SettingsChanges: settingsMod.Listen,
		Audit: auditMod.Run, PrepareAudit: auditMod.Maintain,
		Usage: usageMod.Run,
		Privacy: func(r chi.Router) {
			r.Use(appsMod.Service().Authenticate, rateLimit(usageMod.Limiter()))
			privacyMod.StandaloneRoutes(r, tokenSecret)
		},
		Gateway: gateway.New(gateway.Deps{
			Apps: appsMod.Service(), Catalog: catalogMod.Service(),
			Privacy: privacyMod.Service(), Policy: policyMod.Service(), Audit: auditMod.Service(), Limiter: usageMod.Limiter(), Usage: usageMod.Recorder(), Budgets: usageMod.Budgets(), Logger: d.Logger, Tracer: d.Tracer,
		}),
	}
}

// tokenSecret hands the privacy module the secret of the authenticated
// application, so that it does not depend on the apps module.
func tokenSecret(ctx context.Context) ([]byte, bool) {
	principal, ok := apps.PrincipalFrom(ctx)
	return principal.TokenSecret, ok
}

// rateLimit applies the request limits to the standalone privacy API. The chat
// data plane does this in the gateway, where it is audited.
func rateLimit(limiter usage.Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, _ := apps.PrincipalFrom(r.Context())
			if verdict := limiter.AllowRequest(r.Context(), principal); !verdict.OK {
				w.Header().Set("Retry-After", strconv.Itoa(max(int(math.Ceil(verdict.RetryAfter.Seconds())), 1)))
				apierror.WriteOpenAI(w, &apierror.Error{
					Status: http.StatusTooManyRequests, Code: "rate_limited", Type: "rate_limit_error",
					Message: "Request rate limit reached. Retry later",
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
