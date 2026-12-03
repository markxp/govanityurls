// Package artifactregistry provides a [registry.Registry] implementation for
// Google Cloud Artifact Registry Go module repositories.
package artifactregistry

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/markxp/govanityurls/registry"
	"github.com/markxp/govanityurls/storage"
)

const hostSuffix = "-go.pkg.dev"

var _ registry.Registry = (*Registry)(nil)

// ErrInvalidURL reports an Artifact Registry Go module repository URL that does
// not match https://<region>-go.pkg.dev/<project>/<repository>.
var ErrInvalidURL = errors.New("artifactregistry: invalid Go module repository URL (expected https://<region>-go.pkg.dev/<project>/<repository>)")

// ErrUnsupportedVCS reports a non-"mod" VCS configured with an Artifact Registry
// Go module proxy URL.
var ErrUnsupportedVCS = errors.New(`artifactregistry: Artifact Registry Go repositories only support vcs "mod"`)

// ErrSubdirNotSupported reports a non-empty Subdir configured with an Artifact
// Registry Go module proxy URL (subdir is invalid with vcs "mod").
var ErrSubdirNotSupported = errors.New(`artifactregistry: subdir cannot be used with vcs "mod"`)

// Registry implements [registry.Registry] for Google Cloud Artifact Registry
// Go module repositories ("https://<region>-go.pkg.dev/<project>/<repository>").
//
// Because Artifact Registry hosts versioned module archives rather than browsable
// source trees, Normalize sets cfg.VCS to "mod" when empty and leaves cfg.Display
// unchanged so callers can configure or derive go-source metadata independently.
type Registry struct{}

// NewRegistry returns a new Artifact Registry [Registry].
func NewRegistry() *Registry {
	return &Registry{}
}

// Match reports whether repoURL is an HTTPS Artifact Registry Go module repository URL.
func (r *Registry) Match(repoURL string) bool {
	_, _, _, ok := parseProxyURL(repoURL)
	return ok
}

// Normalize validates and canonicalizes cfg.Repo to
// https://<region>-go.pkg.dev/<project>/<repository>, sets cfg.VCS to "mod" when
// empty, and rejects non-"mod" VCS values or non-empty Subdir values.
func (r *Registry) Normalize(cfg *storage.RepoConfig) error {
	if cfg == nil {
		return errors.New("artifactregistry: repo config must not be nil")
	}

	host, project, repo, ok := parseProxyURL(cfg.Repo)
	if !ok {
		return ErrInvalidURL
	}

	if strings.TrimSpace(cfg.Subdir) != "" {
		return ErrSubdirNotSupported
	}

	vcs := strings.TrimSpace(cfg.VCS)
	if vcs == "" {
		cfg.VCS = "mod"
	} else if vcs != "mod" {
		return ErrUnsupportedVCS
	}

	cfg.Repo = fmt.Sprintf("https://%s/%s/%s", host, project, repo)
	return nil
}

func parseProxyURL(rawURL string) (host, project, repo string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || u.User != nil {
		return "", "", "", false
	}

	host = strings.ToLower(u.Hostname())
	if !strings.HasSuffix(host, hostSuffix) || len(host) <= len(hostSuffix) || u.Port() != "" {
		return "", "", "", false
	}

	path := strings.Trim(u.Path, "/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	return host, parts[0], parts[1], true
}
