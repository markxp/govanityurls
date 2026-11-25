// Copyright 2017 Google Inc. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package govanityurls

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/markxp/govanityurls/internal/repofix"
	"github.com/markxp/govanityurls/internal/ui"
	"github.com/markxp/govanityurls/registry"
	"github.com/markxp/govanityurls/storage"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type fallbackConfig struct {
	checker  registry.RepoChecker
	registry registry.Registry
}

// App represents a configured Go vanity URL HTTP application.
type App struct {
	host          string
	cacheMaxAge   int
	storage       storage.Storage
	fallback      *fallbackConfig
	fixer         *repofix.Fixer
	taskSubmitter TaskSubmitter
	logger        AttrLogger
}

// NewApp creates a new App backed by store and configured via functional AppOptions.
// It panics if store is nil.
func NewApp(store storage.Storage, opts ...AppOption) *App {
	if store == nil {
		panic("govanityurls: NewApp requires a non-nil storage.Storage")
	}

	app := &App{
		cacheMaxAge: 300,
		storage:     store,
		fixer:       repofix.New(),
		logger:      slog.Default(),
	}

	for _, opt := range opts {
		if opt != nil {
			opt(app)
		}
	}

	return app
}

// RegisterShutdownFunc registers storage and task-submitter cleanup on HTTP server shutdown.
func (app *App) RegisterShutdownFunc(s *http.Server) {
	s.RegisterOnShutdown(func() {
		if err := app.storage.Close(context.TODO()); err != nil {
			app.logger.LogAttrs(context.TODO(), slog.LevelError, "Failed to close storage", slog.Any("error", err))
		}
		if app.taskSubmitter != nil {
			if err := app.taskSubmitter.Close(context.TODO()); err != nil {
				app.logger.LogAttrs(context.TODO(), slog.LevelError, "Failed to close task client", slog.Any("error", err))
			}
		}
	})
}

func (app *App) getIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	host := app.derivedHost(r)
	paths, err := app.storage.ListAll(ctx)
	if err != nil {
		app.logger.LogAttrs(ctx, slog.LevelError, "Failed to list paths", slog.Any("error", err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if err := ui.RenderIndex(w, ui.IndexData{
		Host:  host,
		Paths: paths,
	}); err != nil {
		http.Error(w, "cannot render the page", http.StatusInternalServerError)
	}
}

func (app *App) getRepo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rawPath := strings.Trim(r.PathValue("path"), "/")
	if rawPath == "" {
		http.NotFound(w, r)
		return
	}

	isGoGet := r.URL.Query().Get("go-get") == "1"
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(attrGoGet.Bool(isGoGet))

	fullPathSegments := strings.Split(rawPath, "/")
	repoName := fullPathSegments[0]

	var config *storage.RepoConfig
	var err error
	var modulePath string
	var subpath string

	// 1. Recursive longest-prefix search for module root.
	for i := len(fullPathSegments); i > 0; i-- {
		currentPrefix := strings.Join(fullPathSegments[:i], "/")
		config, err = app.storage.Get(ctx, "/"+currentPrefix)
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		if config != nil {
			modulePath = currentPrefix
			if i < len(fullPathSegments) {
				subpath = strings.Join(fullPathSegments[i:], "/")
			}
			break
		}
	}

	// 2. Fallback lookup on first segment when no match exists in storage.
	if config == nil && app.fallback != nil {
		repoURL, err := app.fallback.checker.CheckRepo(ctx, repoName)
		if err == nil && repoURL != "" {
			config = &storage.RepoConfig{
				Repo: repoURL,
			}
			config, err = app.fixer.Fix(repoName, config)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}
			_ = app.doRegisterRepo(ctx, repoName, config)
			modulePath = repoName
			if len(fullPathSegments) > 1 {
				subpath = strings.Join(fullPathSegments[1:], "/")
			}
		}
	}

	if config == nil {
		w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", app.cacheMaxAge))
		http.NotFound(w, r)
		return
	}

	attrs := []attribute.KeyValue{
		attrModulePath.String(modulePath),
	}
	if subpath != "" {
		attrs = append(attrs, attrModuleSubpath.String(subpath))
	}
	span.SetAttributes(attrs...)

	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", app.cacheMaxAge))
	if err := ui.RenderVanityPage(w, ui.VanityPageData{
		Import:  app.derivedHost(r) + "/" + modulePath,
		Subpath: subpath,
		Repo:    config.Repo,
		Display: config.Display,
		VCS:     config.VCS,
		Subdir:  config.Subdir,
		IsGoGet: isGoGet,
	}); err != nil {
		app.logger.LogAttrs(ctx, slog.LevelError, "Failed to render vanity page", slog.Any("error", err))
		http.Error(w, "cannot render the page", http.StatusInternalServerError)
	}
}

func (app *App) derivedHost(r *http.Request) string {
	host := app.host
	if host == "" {
		host = r.Host
	}
	return host
}
