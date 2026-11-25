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

// WithFallback configures a repository fallback lookup checker and its registry fixer
// (ignored unless both checker and reg are non-nil).
func WithFallback(checker registry.RepoChecker, reg registry.Registry) AppOption {
	return func(app *App) {
		if checker != nil && reg != nil {
			app.fallback = &fallbackConfig{
				checker:  checker,
				registry: reg,
			}
			app.fixer.Add(reg)
		}
	}
}

// WithRegistries registers additional VCS metadata providers on the App fixer.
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
