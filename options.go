package govanityurls

import "github.com/markxp/govanityurls/registry"

// AppOption configures a govanityurls App constructed with NewApp.
type AppOption func(*App)

// WithHost sets the vanity import host name rendered in index, admin, go-get
// meta tag, and browser landing pages. When empty (the default), each request's
// HTTP Host header is used instead.
func WithHost(host string) AppOption {
	return func(app *App) {
		app.host = host
	}
}

// WithCacheMaxAge sets the public Cache-Control max-age header value in seconds
// for vanity URL and 404 responses (defaults to 300; values <= 0 are ignored).
func WithCacheMaxAge(seconds int) AppOption {
	return func(app *App) {
		if seconds > 0 {
			app.cacheMaxAge = seconds
		}
	}
}

// WithFallback configures a fallback repository resolver invoked when an import path
// is missing from primary storage (ignored if resolver is nil). Resolved configs
// are validated through registered providers and persisted back to storage.
func WithFallback(resolver registry.FallbackResolver) AppOption {
	return func(app *App) {
		if resolver != nil {
			app.fallback = resolver
		}
	}
}

// WithRegistries appends source-hosting metadata providers used to match and
// normalize repository configurations during /_admin, /_internal/registerRepo,
// and fallback resolution (evaluated in registration order; nil entries are
// ignored). No providers are registered by default.
func WithRegistries(registries ...registry.Registry) AppOption {
	return func(app *App) {
		for _, reg := range registries {
			app.fixer.Add(reg)
		}
	}
}

// WithTaskSubmitter configures asynchronous write-back of repository configurations
// via submitter. When nil (the default), registrations write synchronously to
// storage; when task submission fails at runtime, writes fall back to storage.Set.
func WithTaskSubmitter(submitter TaskSubmitter) AppOption {
	return func(app *App) {
		app.taskSubmitter = submitter
	}
}

// WithLogger sets a custom AttrLogger for request and shutdown logging
// (ignored if nil; defaults to slog.Default()).
func WithLogger(logger AttrLogger) AppOption {
	return func(app *App) {
		if logger != nil {
			app.logger = logger
		}
	}
}

// WithPageRenderer sets a custom PageRenderer suite used for the human-facing
// index, admin form, and module landing pages (ignored if nil; defaults to the
// built-in embedded Material Design 3 renderer). Machine-readable "?go-get=1"
// responses always use RenderGoGetMeta.
func WithPageRenderer(renderer PageRenderer) AppOption {
	return func(app *App) {
		if renderer != nil {
			app.renderer = renderer
		}
	}
}
