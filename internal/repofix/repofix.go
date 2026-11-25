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
		return nil, errors.New("repo config is required")
	}

	config.Repo = strings.TrimSpace(config.Repo)
	config.VCS = strings.TrimSpace(config.VCS)
	config.Display = strings.TrimSpace(config.Display)
	config.Subdir = strings.Trim(strings.TrimSpace(config.Subdir), "/")

	if config.Repo == "" {
		return config, errors.New("repo is required")
	}
	if err := validateSubdir(config.Subdir); err != nil {
		return config, err
	}

	u, err := url.Parse(config.Repo)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return config, fmt.Errorf("invalid repo URL: %w", err)
	}
	if u.Scheme != "https" {
		return config, errors.New(`"repo" is where the source code is stored, e.g. "https://github.com/user/code"`)
	}

	for _, reg := range f.registries {
		if reg.Match(config.Repo) {
			if err := reg.Normalize(config); err != nil {
				return config, err
			}
			break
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

func validateSubdir(subdir string) error {
	if subdir == "" {
		return nil
	}
	if strings.ContainsFunc(subdir, unicode.IsSpace) {
		return errors.New("subdir must not contain whitespace")
	}
	if strings.Contains(subdir, `\`) {
		return errors.New(`subdir must use forward slashes ('/') instead of backslashes`)
	}
	for _, seg := range strings.Split(subdir, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errors.New("subdir must not contain empty, '.', or '..' path segments")
		}
	}
	return nil
}
