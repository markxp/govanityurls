// Package registry defines the core interfaces for source-hosting metadata
// normalization and fallback repository resolution.
package registry

import (
	"context"

	"github.com/markxp/govanityurls/storage"
)

// Registry matches a repository URL for a source-hosting provider and normalizes
// or populates default VCS and go-source Display metadata on a RepoConfig.
type Registry interface {
	// Match reports whether repoURL belongs to this provider.
	Match(repoURL string) bool

	// Normalize validates and canonicalizes cfg.Repo and populates default
	// cfg.VCS and cfg.Display (incorporating an explicit cfg.Subdir) when empty.
	Normalize(cfg *storage.RepoConfig) error
}

// FallbackResolver resolves an unregistered module name directly into a
// normalized *storage.RepoConfig (returning nil, nil when not found).
type FallbackResolver interface {
	Resolve(ctx context.Context, moduleName string) (*storage.RepoConfig, error)
}
