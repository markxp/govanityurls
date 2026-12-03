// Package repofix validates and normalizes repository configurations against
// registered source-hosting providers before storage persistence.
package repofix

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/markxp/govanityurls/registry"
	"github.com/markxp/govanityurls/storage"
)

// Validation errors returned by Fixer.Fix.
var (
	ErrNilConfig            = errors.New("repo config is required")
	ErrRepoRequired         = errors.New("repo is required")
	ErrInvalidRepoURL       = errors.New("invalid repo URL")
	ErrInvalidRepoFormat    = errors.New(`"repo" is where the source code is stored, e.g. "https://github.com/user/code"`)
	ErrVCSRequired          = errors.New("vcs is required")
	ErrUnknownVCS           = errors.New(`unknown version control system (vcs), must be one of "git", "hg", "svn", "bzr", "fossil", or "mod"(Go 1.25+ module)`)
	ErrDisplayRequired      = errors.New("display is required")
	ErrInvalidDisplayFormat = errors.New(`"display" should have at least 3 fields: "home", "directory", "file" templates`)
	ErrSubdirWhitespace     = errors.New("subdir must not contain whitespace")
	ErrSubdirBackslash      = errors.New(`subdir must use forward slashes ('/') instead of backslashes`)
	ErrSubdirInvalidSegment = errors.New("subdir must not contain empty, '.', or '..' path segments")
)

var (
	repoRe = regexp.MustCompile(`^https://\S+$`)
	vcsRe  = regexp.MustCompile(`^(git|hg|svn|bzr|fossil|mod)$`)
)

// Fixer matches repository URLs against registered providers to normalize and
// validate repository configurations before persistence.
type Fixer struct {
	registries []registry.Registry
}

// New creates a Fixer pre-populated with any non-nil registries.
func New(registries ...registry.Registry) *Fixer {
	f := &Fixer{}
	for _, r := range registries {
		f.Add(r)
	}
	return f
}

// Add appends a non-nil Registry to the Fixer.
func (f *Fixer) Add(reg registry.Registry) {
	if reg == nil {
		return
	}
	f.registries = append(f.registries, reg)
}

// Fix normalizes config using the first matching Registry (if any) and validates
// all required repository fields. Subdir is never inferred automatically; only an
// explicit non-empty Subdir is trimmed and validated.
func (f *Fixer) Fix(config *storage.RepoConfig) (*storage.RepoConfig, error) {
	if config == nil {
		return nil, ErrNilConfig
	}

	config.Repo = strings.TrimSpace(config.Repo)
	config.VCS = strings.TrimSpace(config.VCS)
	config.Display = strings.TrimSpace(config.Display)
	config.Subdir = strings.Trim(strings.TrimSpace(config.Subdir), "/")

	if config.Repo == "" {
		return config, ErrRepoRequired
	}
	if err := validateSubdir(config.Subdir); err != nil {
		return config, err
	}

	u, err := url.Parse(config.Repo)
	if err != nil {
		return config, fmt.Errorf("%w: %w", ErrInvalidRepoURL, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return config, ErrInvalidRepoURL
	}
	if u.Scheme != "https" {
		return config, ErrInvalidRepoFormat
	}

	for _, reg := range f.registries {
		if reg.Match(config.Repo) {
			if err := reg.Normalize(config); err != nil {
				return config, err
			}
			break
		}
	}

	if fields := strings.Fields(config.Display); len(fields) == 1 {
		for _, reg := range f.registries {
			if reg.Match(fields[0]) {
				displayCfg := &storage.RepoConfig{Repo: fields[0]}
				if err := reg.Normalize(displayCfg); err != nil {
					return config, err
				}
				if displayCfg.Display != "" {
					config.Display = displayCfg.Display
				}
				break
			}
		}
	}

	if !repoRe.MatchString(config.Repo) {
		return config, ErrInvalidRepoFormat
	}

	if config.VCS == "" {
		return config, ErrVCSRequired
	}
	if !vcsRe.MatchString(config.VCS) {
		return config, ErrUnknownVCS
	}

	if config.Display == "" {
		return config, ErrDisplayRequired
	}

	// Validate Display format: should have at least 3 fields (`home`, `directory`, `file` templates).
	displayFields := strings.Fields(config.Display)
	if len(displayFields) < 3 {
		return config, ErrInvalidDisplayFormat
	}

	return config, nil
}

func validateSubdir(subdir string) error {
	if subdir == "" {
		return nil
	}
	if strings.ContainsFunc(subdir, unicode.IsSpace) {
		return ErrSubdirWhitespace
	}
	if strings.Contains(subdir, `\`) {
		return ErrSubdirBackslash
	}
	for _, seg := range strings.Split(subdir, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return ErrSubdirInvalidSegment
		}
	}
	return nil
}
