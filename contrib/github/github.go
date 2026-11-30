// Package github provides a [registry.Registry] implementation for GitHub repositories.
package github

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/markxp/govanityurls/registry"
	"github.com/markxp/govanityurls/storage"
)

const hostName = "github.com"

var _ registry.Registry = (*Registry)(nil)

// Registry implements [registry.Registry] for GitHub repositories.
type Registry struct {
	branch string
	vcs    string
}

// Option configures a GitHub [Registry].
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

// NewRegistry creates a validated GitHub [Registry] (defaulting branch to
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
		return nil, fmt.Errorf("github: invalid branch %q", r.branch)
	}
	if r.vcs != "git" && r.vcs != "hg" {
		return nil, fmt.Errorf("github: unsupported default vcs %q (must be \"git\" or \"hg\")", r.vcs)
	}
	return r, nil
}

// Match reports whether repoURL is an HTTPS GitHub repository URL.
func (r *Registry) Match(repoURL string) bool {
	u, err := url.Parse(strings.TrimSpace(repoURL))
	return err == nil && u.Scheme == "https" && strings.EqualFold(u.Host, hostName)
}

// Normalize validates and canonicalizes cfg.Repo to https://github.com/<owner>/<repo>,
// populates cfg.VCS when empty, and populates go-source Display URL templates
// (incorporating an explicit cfg.Subdir) when empty.
func (r *Registry) Normalize(cfg *storage.RepoConfig) error {
	if cfg == nil {
		return errors.New("github: repo config must not be nil")
	}
	owner, repo, err := parseRepoURL(cfg.Repo)
	if err != nil {
		return err
	}

	cfg.Repo = fmt.Sprintf("https://%s/%s/%s", hostName, owner, repo)
	if strings.TrimSpace(cfg.VCS) == "" {
		cfg.VCS = r.vcs
	}

	if strings.TrimSpace(cfg.Display) == "" {
		subdir := strings.Trim(strings.TrimSpace(cfg.Subdir), "/")
		if subdir == "" {
			cfg.Display = fmt.Sprintf("%s %s/tree/%s{/dir} %s/blob/%s{/dir}/{file}#L{line}", cfg.Repo, cfg.Repo, r.branch, cfg.Repo, r.branch)
		} else {
			cfg.Display = fmt.Sprintf("%s %s/tree/%s/%s{/dir} %s/blob/%s/%s{/dir}/{file}#L{line}", cfg.Repo, cfg.Repo, r.branch, subdir, cfg.Repo, r.branch, subdir)
		}
	}
	return nil
}

func parseRepoURL(rawURL string) (owner, repo string, err error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, hostName) {
		return "", "", fmt.Errorf("github: invalid GitHub URL %q", rawURL)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", "", fmt.Errorf("github: URL %q must not contain credentials, query, or fragment", rawURL)
	}

	p := strings.Trim(u.Path, "/")
	p = strings.TrimSuffix(p, ".git")
	p = strings.Trim(p, "/")
	segs := strings.Split(p, "/")
	if len(segs) != 2 || !isCleanSegment(segs[0]) || !isCleanSegment(segs[1]) {
		return "", "", fmt.Errorf("github: URL %q must match https://github.com/<owner>/<repo>", rawURL)
	}
	return segs[0], segs[1], nil
}

func isCleanSegment(seg string) bool {
	return seg != "" && seg != "." && seg != ".." && !strings.ContainsFunc(seg, unicode.IsSpace)
}
