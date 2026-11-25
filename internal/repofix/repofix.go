package repofix

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/markxp/govanityurls/registry"
	"github.com/markxp/govanityurls/storage"
)

var (
	repoRe = regexp.MustCompile(`^https://.*$`)
	vcsRe  = regexp.MustCompile(`^(git|hg|svn|bzr|fossil|mod)$`)
)

// Fixer matches import hostnames with registries to complete and validate repository configurations.
type Fixer struct {
	registries map[string]registry.Registry
}

// New creates a Fixer pre-populated with any non-nil registries.
func New(registries ...registry.Registry) *Fixer {
	f := &Fixer{
		registries: make(map[string]registry.Registry, len(registries)),
	}
	for _, r := range registries {
		f.Add(r)
	}
	return f
}

// Add registers a non-nil Registry on the Fixer keyed by its ServerName.
func (f *Fixer) Add(reg registry.Registry) {
	if reg == nil {
		return
	}
	if f.registries == nil {
		f.registries = make(map[string]registry.Registry)
	}
	f.registries[reg.ServerName()] = reg
}

// Fix applies matching registry defaults to missing fields in config and validates the result.
func (f *Fixer) Fix(importPath string, config *storage.RepoConfig) (*storage.RepoConfig, error) {
	if config == nil {
		return nil, errors.New("repo config is required")
	}
	if config.Repo == "" {
		return config, errors.New("repo is required")
	}
	u, err := url.Parse(config.Repo)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return config, fmt.Errorf("invalid repo URL: %w", err)
	}

	if reg, ok := f.registries[u.Host]; ok {
		if config.VCS == "" {
			config.VCS = reg.VCS()
		}
		if config.Display == "" {
			config.Display = reg.Display(importPath, config.Repo)
		}
		if config.Subdir == "" {
			config.Subdir = reg.Subdir(importPath, config.Repo)
		}
	}

	if !repoRe.MatchString(config.Repo) {
		return config, errors.New(`"repo" is where the source code is stored, e.g. "https://github.com/user/code"`)
	}

	if config.VCS == "" {
		return config, errors.New("vcs is required")
	}
	if !vcsRe.MatchString(config.VCS) {
		return config, errors.New(`unknown version control system (vcs), must be one of "git", "hg", "svn", "bzr", "fossil", or "mod"(Go 1.25+ module)`)
	}

	if config.Display == "" {
		return config, errors.New("display is required")
	}

	// Validate Display format: should have at least 3 fields (`home`, `directory`, `file` templates).
	displayFields := strings.Fields(config.Display)
	if len(displayFields) < 3 {
		return config, errors.New(`"display" should have at least 3 fields: "home", "directory", "file" templates`)
	}

	return config, nil
}

// ExtractSubdir extracts the subdirectory of the import path based on the repo URL.
// It trims trailing slashes and any ".git" suffix from repo, locates the matching
// repository name segment inside importPath, and returns all trailing segments.
func ExtractSubdir(importPath, repo string) string {
	repo = strings.TrimSuffix(repo, "/")
	parts := strings.Split(repo, "/")
	if len(parts) < 1 {
		return ""
	}
	repoName := strings.TrimSuffix(parts[len(parts)-1], ".git")

	importParts := strings.Split(importPath, "/")
	for i, part := range importParts {
		if part == repoName {
			if i+1 < len(importParts) {
				return strings.Join(importParts[i+1:], "/")
			}
			return ""
		}
	}
	return ""
}
