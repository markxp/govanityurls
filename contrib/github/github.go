package github

import (
	"fmt"

	"github.com/markxp/govanityurls/internal/repofix"
	"github.com/markxp/govanityurls/registry"
)

var _ registry.Registry = (*Registry)(nil)

// Registry implements registry.Registry for GitHub repositories.
type Registry struct {
	Branch     string
	DefaultVCS string
}

// ServerName returns the host name of the registry.
func (r *Registry) ServerName() string {
	return "github.com"
}

// VCS returns the version control system used by the registry.
func (r *Registry) VCS() string {
	if r.DefaultVCS == "" || r.DefaultVCS == "git" {
		return "git"
	}
	return "hg"
}

// Display returns the content for `go-source` meta tag from the second to the fourth field.
// It returns 3 fields: `ui-home`, `ui-directory`, `ui-file`.
func (r *Registry) Display(importPath, repo string) string {
	b := r.Branch
	if b == "" {
		b = "main"
	}

	// GitHub repo URL is also the UI home URL.
	// For example: https://github.com/user/repo
	return fmt.Sprintf("%s %s/tree/%s{/dir} %s/blob/%s{/dir}/{file}#L{line}", repo, repo, b, repo, b)
}

// Subdir returns the subdirectory of the import path.
func (r *Registry) Subdir(importPath, repo string) string {
	return repofix.ExtractSubdir(importPath, repo)
}
