package govanityurls

import "github.com/markxp/govanityurls/registry"

// AppOption configures a govanityurls App constructed with NewApp.
type AppOption func(*App)

// WithHost sets the vanity import host name rendered in index, admin, and meta tag pages.
func WithHost(host string) AppOption {
	return func(app *App) {
		app.host = host
	}
}

// WithCacheMaxAge sets the public Cache-Control max-age in seconds (ignored if <= 0).
func WithCacheMaxAge(seconds int) AppOption {
	return func(app *App) {
		if seconds > 0 {
			app.cacheMaxAge = seconds
		}
	}
}

// WithFallback configures a fallback repository resolver invoked when an import path
// is missing from primary storage (ignored if resolver is nil).
func WithFallback(resolver registry.FallbackResolver) AppOption {
	return func(app *App) {
		if resolver != nil {
			app.fallback = resolver
		}
	}
}

// WithRegistries registers additional VCS metadata normalization providers on the App fixer.
func WithRegistries(registries ...registry.Registry) AppOption {
	return func(app *App) {
		for _, reg := range registries {
			app.fixer.Add(reg)
		}
	}
}

// WithTaskSubmitter configures asynchronous repository registration via submitter.
func WithTaskSubmitter(submitter TaskSubmitter) AppOption {
	return func(app *App) {
		app.taskSubmitter = submitter
	}
}

// WithLogger sets a custom AttrLogger for request and shutdown logging (ignored if nil).
func WithLogger(logger AttrLogger) AppOption {
	return func(app *App) {
		if logger != nil {
			app.logger = logger
		}
	}
}
