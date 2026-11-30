// Package cloudsourcerepo provides a [registry.Registry] and [registry.FallbackResolver]
// implementation backed by Google Cloud Source Repositories.
package cloudsourcerepo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"github.com/markxp/govanityurls/registry"
	"github.com/markxp/govanityurls/storage"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	sourcerepo "google.golang.org/api/sourcerepo/v1"
)

const (
	codeHostPrefix = "source.developers.google.com"
	uiHostPrefix   = "source.cloud.google.com"
)

var tracer = otel.Tracer("github.com/markxp/govanityurls/contrib/gcp/cloudsourcerepo")

var (
	_ registry.Registry         = (*Registry)(nil)
	_ registry.FallbackResolver = (*Registry)(nil)
)

// Registry implements [registry.Registry] and [registry.FallbackResolver] for
// Google Cloud Source Repositories.
//
// When used as a [registry.Registry] (Match and Normalize), it parses the GCP
// project and repository directly from any HTTPS Cloud Source Repositories git
// or Cloud Console URL and generates "go-source" Display URL templates using the
// branch configured via [WithBranch] (default "main").
//
// When used as a [registry.FallbackResolver] (Resolve), it queries the GCP
// project configured in [NewRegistry] for missing module roots and normalizes the
// discovered repository clone URL using the same configured static branch.
type Registry struct {
	svc       *sourcerepo.Service
	projectID string
	branch    string
}

type config struct {
	branch     string
	clientOpts []option.ClientOption
}

// Option configures a Google Cloud Source Repositories [Registry].
type Option func(*config)

// WithBranch overrides the default static branch name ("main") interpolated into
// generated "go-source" Display URL templates by both [Registry.Normalize] and
// [Registry.Resolve].
func WithBranch(branch string) Option {
	return func(c *config) {
		c.branch = strings.TrimSpace(branch)
	}
}

// WithClientOptions appends Google API client options passed to sourcerepo.NewService.
func WithClientOptions(opts ...option.ClientOption) Option {
	return func(c *config) {
		c.clientOpts = append(c.clientOpts, opts...)
	}
}

// NewRegistry creates a validated Google Cloud Source Repositories [Registry] and
// [registry.FallbackResolver].
//
// How projectID and branch are resolved:
//   - projectID is trimmed and validated upfront. In [Registry.Resolve]
//     (used when a vanity path is missing from primary storage), it determines
//     the GCP project queried via the CSR v1 API ("projects/<projectID>/repos/<moduleName>").
//     In [Registry.Match] and [Registry.Normalize], the project ID is parsed from
//     each input URL rather than restricting to projectID.
//   - branch defaults to "main" and can be overridden with [WithBranch]. Because
//     the CSR v1 projects.repos.get endpoint does not report a repository's
//     default branch, [Registry.Resolve] passes the returned clone URL through
//     [Registry.Normalize], interpolating this static branch into the generated
//     "go-source" Display templates.
//
// NewRegistry returns an error immediately if projectID is empty or malformed,
// the configured branch is empty or contains whitespace or ":", or initializing
// the Cloud Source Repositories API client fails.
func NewRegistry(ctx context.Context, projectID string, opts ...Option) (*Registry, error) {
	projectID = strings.TrimSpace(projectID)
	if !isCleanSegment(projectID) {
		return nil, errors.New("cloudsourcerepo: projectID must be a non-empty valid project identifier")
	}

	cfg := &config{
		branch: "main",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}

	if cfg.branch == "" || strings.ContainsFunc(cfg.branch, unicode.IsSpace) || strings.Contains(cfg.branch, ":") {
		return nil, fmt.Errorf("cloudsourcerepo: invalid branch %q", cfg.branch)
	}

	svc, err := sourcerepo.NewService(ctx, cfg.clientOpts...)
	if err != nil {
		return nil, fmt.Errorf("cloudsourcerepo: init service: %w", err)
	}

	return &Registry{
		svc:       svc,
		projectID: projectID,
		branch:    cfg.branch,
	}, nil
}

// Match reports whether repoURL is an HTTPS Google Cloud Source Repositories git or
// Cloud Console URL.
func (r *Registry) Match(repoURL string) bool {
	u, err := url.Parse(strings.TrimSpace(repoURL))
	if err != nil || u.Scheme != "https" {
		return false
	}
	return strings.EqualFold(u.Host, codeHostPrefix) || strings.EqualFold(u.Host, uiHostPrefix)
}

// Normalize validates and canonicalizes cfg.Repo to its source.developers.google.com
// clone URL, defaults VCS to "git" (rejecting values other than "git" and "mod"), and
// populates go-source Display URL templates (incorporating an explicit cfg.Subdir) when empty.
func (r *Registry) Normalize(cfg *storage.RepoConfig) error {
	if cfg == nil {
		return errors.New("cloudsourcerepo: repo config must not be nil")
	}

	proj, repo, err := parseCSRURL(cfg.Repo)
	if err != nil {
		return err
	}

	cfg.Repo = fmt.Sprintf("https://%s/p/%s/r/%s", codeHostPrefix, proj, repo)

	vcs := strings.TrimSpace(cfg.VCS)
	if vcs == "" {
		vcs = "git"
	}
	if vcs != "git" && vcs != "mod" {
		return fmt.Errorf("cloudsourcerepo: unsupported vcs %q (must be \"git\" or \"mod\")", vcs)
	}
	cfg.VCS = vcs

	if strings.TrimSpace(cfg.Display) == "" {
		uiHome := fmt.Sprintf("https://%s/%s/%s", uiHostPrefix, proj, repo)
		subdir := strings.Trim(strings.TrimSpace(cfg.Subdir), "/")
		if subdir == "" {
			cfg.Display = fmt.Sprintf("%s %s/+/%s:{dir} %s/+/%s:{dir}/{file}#L{line}", uiHome, uiHome, r.branch, uiHome, r.branch)
		} else {
			cfg.Display = fmt.Sprintf("%s %s/+/%s:%s{/dir} %s/+/%s:%s{/dir}/{file}#L{line}", uiHome, uiHome, r.branch, subdir, uiHome, r.branch, subdir)
		}
	}

	return nil
}

// Resolve queries Google Cloud Source Repositories for moduleName and returns a normalized
// *storage.RepoConfig, or (nil, nil) if the repository does not exist (HTTP 404).
func (r *Registry) Resolve(ctx context.Context, moduleName string) (*storage.RepoConfig, error) {
	ctx, span := tracer.Start(ctx, "cloudsourcerepo.Resolve")
	defer span.End()

	repoName := strings.Trim(strings.TrimSpace(moduleName), "/")
	if repoName == "" {
		return nil, nil
	}

	resourceName := fmt.Sprintf("projects/%s/repos/%s", r.projectID, repoName)
	span.SetAttributes(attribute.String("csr.resource", resourceName))

	repo, err := r.svc.Projects.Repos.Get(resourceName).Context(ctx).Do()
	if err != nil {
		var gErr *googleapi.Error
		if errors.As(err, &gErr) && gErr.Code == http.StatusNotFound {
			return nil, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, fmt.Errorf("cloudsourcerepo: get repository %q: %w", resourceName, err)
	}

	cfg := &storage.RepoConfig{Repo: repo.Url}
	if err := r.Normalize(cfg); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	return cfg, nil
}

func parseCSRURL(rawURL string) (proj, repo string, err error) {
	trimmed := strings.TrimSpace(rawURL)
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", "", fmt.Errorf("cloudsourcerepo: invalid CSR URL %q", rawURL)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", "", fmt.Errorf("cloudsourcerepo: URL %q must not contain credentials, query, or fragment", rawURL)
	}

	host := strings.ToLower(u.Host)
	p := strings.Trim(u.Path, "/")
	if host == uiHostPrefix {
		if idx := strings.Index(p, "/+/"); idx != -1 {
			p = p[:idx]
		}
		p = strings.TrimSuffix(p, "/+")
	}

	p = strings.Trim(p, "/")
	p = strings.TrimSuffix(p, ".git")
	p = strings.Trim(p, "/")
	if p == "" {
		return "", "", fmt.Errorf("cloudsourcerepo: URL %q missing project and repository path", rawURL)
	}

	segs := strings.Split(p, "/")
	var repoSegs []string

	switch host {
	case codeHostPrefix:
		if len(segs) < 4 || segs[0] != "p" || segs[2] != "r" {
			return "", "", fmt.Errorf("cloudsourcerepo: git URL %q must match /p/<project>/r/<repo>", rawURL)
		}
		proj = segs[1]
		repoSegs = segs[3:]
	case uiHostPrefix:
		if segs[0] == "p" {
			if len(segs) < 4 || segs[2] != "r" {
				return "", "", fmt.Errorf("cloudsourcerepo: console URL %q must match /<project>/<repo> or /p/<project>/r/<repo>", rawURL)
			}
			proj = segs[1]
			repoSegs = segs[3:]
		} else {
			if len(segs) < 2 {
				return "", "", fmt.Errorf("cloudsourcerepo: console URL %q must match /<project>/<repo>", rawURL)
			}
			proj = segs[0]
			repoSegs = segs[1:]
		}
	default:
		return "", "", fmt.Errorf("cloudsourcerepo: unsupported host %q", u.Host)
	}

	if !isCleanSegment(proj) {
		return "", "", fmt.Errorf("cloudsourcerepo: invalid project segment in %q", rawURL)
	}
	for _, seg := range repoSegs {
		if !isCleanSegment(seg) {
			return "", "", fmt.Errorf("cloudsourcerepo: invalid repository segment in %q", rawURL)
		}
	}

	return proj, strings.Join(repoSegs, "/"), nil
}

func isCleanSegment(seg string) bool {
	return seg != "" && seg != "." && seg != ".." && !strings.ContainsFunc(seg, unicode.IsSpace)
}
