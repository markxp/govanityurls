// Package bitbucket provides a [registry.Registry] implementation for Bitbucket repositories.
package bitbucket

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/markxp/govanityurls/registry"
	"github.com/markxp/govanityurls/storage"
)

const hostName = "bitbucket.org"

var _ registry.Registry = (*Registry)(nil)

// Registry implements [registry.Registry] for Bitbucket repositories.
type Registry struct {
	branch string
	vcs    string
}

// Option configures a Bitbucket [Registry].
type Option func(*Registry)

// WithBranch overrides the default branch name ("main") used in generated
// go-source Display URL templates.
func WithBranch(branch string) Option {
	return func(r *Registry) {
		r.branch = strings.TrimSpace(branch)
	}
}

// WithVCS sets the default VCS ("git" or "hg") applied when RepoConfig.VCS is empty.
func WithVCS(vcs string) Option {
	return func(r *Registry) {
		r.vcs = strings.TrimSpace(vcs)
	}
}

// NewRegistry creates a validated Bitbucket [Registry] (defaulting branch to
// "main" and VCS to "git"). It returns an error if a configured branch is
// empty or contains whitespace, or if VCS is not "git" or "hg".
func NewRegistry(opts ...Option) (*Registry, error) {
	r := &Registry{
		branch: "main",
		vcs:    "git",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(r)
		}
	}
	if r.branch == "" || strings.ContainsFunc(r.branch, unicode.IsSpace) {
		return nil, fmt.Errorf("bitbucket: invalid branch %q", r.branch)
	}
	if r.vcs != "git" && r.vcs != "hg" {
		return nil, fmt.Errorf("bitbucket: unsupported default vcs %q (must be \"git\" or \"hg\")", r.vcs)
	}
	return r, nil
}

// Match reports whether repoURL is an HTTPS Bitbucket repository URL.
func (r *Registry) Match(repoURL string) bool {
	u, err := url.Parse(strings.TrimSpace(repoURL))
	return err == nil && u.Scheme == "https" && strings.EqualFold(u.Host, hostName)
}

// Normalize validates and canonicalizes cfg.Repo to https://bitbucket.org/<workspace>/<repo>,
// populates cfg.VCS when empty, and populates go-source Display URL templates
// (incorporating an explicit cfg.Subdir) when empty.
func (r *Registry) Normalize(cfg *storage.RepoConfig) error {
	if cfg == nil {
		return errors.New("bitbucket: repo config must not be nil")
	}
	workspace, repo, err := parseRepoURL(cfg.Repo)
	if err != nil {
		return err
	}

	cfg.Repo = fmt.Sprintf("https://%s/%s/%s", hostName, workspace, repo)
	if strings.TrimSpace(cfg.VCS) == "" {
		cfg.VCS = r.vcs
	}

	if strings.TrimSpace(cfg.Display) == "" {
		subdir := strings.Trim(strings.TrimSpace(cfg.Subdir), "/")
		if subdir == "" {
			cfg.Display = fmt.Sprintf("%s %s/src/%s{/dir} %s/src/%s{/dir}/{file}#lines-{line}", cfg.Repo, cfg.Repo, r.branch, cfg.Repo, r.branch)
		} else {
			cfg.Display = fmt.Sprintf("%s %s/src/%s/%s{/dir} %s/src/%s/%s{/dir}/{file}#lines-{line}", cfg.Repo, cfg.Repo, r.branch, subdir, cfg.Repo, r.branch, subdir)
		}
	}
	return nil
}

func parseRepoURL(rawURL string) (workspace, repo string, err error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, hostName) {
		return "", "", fmt.Errorf("bitbucket: invalid Bitbucket URL %q", rawURL)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", "", fmt.Errorf("bitbucket: URL %q must not contain credentials, query, or fragment", rawURL)
	}

	p := strings.Trim(u.Path, "/")
	p = strings.TrimSuffix(p, ".git")
	p = strings.Trim(p, "/")
	segs := strings.Split(p, "/")
	if len(segs) != 2 || !isCleanSegment(segs[0]) || !isCleanSegment(segs[1]) {
		return "", "", fmt.Errorf("bitbucket: URL %q must match https://bitbucket.org/<workspace>/<repo>", rawURL)
	}
	return segs[0], segs[1], nil
}

func isCleanSegment(seg string) bool {
	return seg != "" && seg != "." && seg != ".." && !strings.ContainsFunc(seg, unicode.IsSpace)
}
