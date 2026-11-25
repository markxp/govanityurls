package registry

import "context"

// RepoChecker resolves a repository URL for a vanity path when no storage entry exists.
type RepoChecker interface {
	CheckRepo(ctx context.Context, name string) (string, error)
}

// Registry defines VCS metadata defaults and go-source / go-import tag templates
// for a source-hosting provider.
type Registry interface {
	// ServerName returns where the source code is stored, e.g. "github.com".
	ServerName() string

	// VCS returns the version control system used by the registry:
	// "git", "hg", "svn", "bzr", "fossil", or "mod" (Go module proxy).
	VCS() string

	// Display returns three space-separated templates (`ui-home`, `ui-directory`, `ui-file`)
	// for the `go-source` meta tag, supporting `{/dir}`, `{dir}`, `{file}`, and `{line}`.
	Display(importPath, repo string) string

	// Subdir returns the subdirectory of importPath within repo (Go 1.25+ go-import subdir).
	Subdir(importPath, repo string) string
}
