package repofix

import (
	"errors"
	"strings"
	"testing"

	"github.com/markxp/govanityurls/storage"
)

type mockRegistry struct {
	err error
}

func (r *mockRegistry) Match(repoURL string) bool {
	return strings.HasPrefix(repoURL, "https://example.com/")
}

func (r *mockRegistry) Normalize(cfg *storage.RepoConfig) error {
	if r.err != nil {
		return r.err
	}
	cfg.Repo = strings.TrimSuffix(cfg.Repo, ".git")
	if cfg.VCS == "" {
		cfg.VCS = "git"
	}
	if cfg.Display == "" {
		cfg.Display = "https://example.com/user/repo https://example.com/user/repo{/dir} https://example.com/user/repo{/dir}/{file}#{line}"
	}
	return nil
}

func TestFixer_VCSValidation(t *testing.T) {
	tests := []struct {
		name    string
		vcs     string
		wantErr error
	}{
		{"valid git", "git", nil},
		{"valid hg", "hg", nil},
		{"valid svn", "svn", nil},
		{"valid bzr", "bzr", nil},
		{"valid fossil", "fossil", nil},
		{"valid mod", "mod", nil},
		{"invalid vcs", "invalid", ErrUnknownVCS},
		{"empty vcs", "", ErrVCSRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixer := New()
			config := &storage.RepoConfig{
				Repo:    "https://other.example/repo",
				VCS:     tt.vcs,
				Display: "home dir file",
			}
			_, err := fixer.Fix(config)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Fix() error = %v, want %v", err, tt.wantErr)
			}

			wantFail := tt.wantErr != nil
			if tt.vcs != "" && vcsRe.MatchString(tt.vcs) == wantFail {
				t.Errorf("vcsRe.MatchString(%q) = %v, want %v", tt.vcs, !wantFail, !wantFail)
			}
		})
	}
}

func TestFixer_NormalizeAndValidation(t *testing.T) {
	t.Run("normalizes via matching registry and never infers Subdir", func(t *testing.T) {
		fixer := New(nil, &mockRegistry{})
		cfg, err := fixer.Fix(&storage.RepoConfig{
			Repo: "  https://example.com/user/repo.git  ",
		})
		if err != nil {
			t.Fatalf("Fix() error = %v", err)
		}
		if cfg.Repo != "https://example.com/user/repo" {
			t.Errorf("Repo = %q, want trimmed URL without .git", cfg.Repo)
		}
		if cfg.VCS != "git" {
			t.Errorf("VCS = %q, want git", cfg.VCS)
		}
		if cfg.Subdir != "" {
			t.Errorf("Subdir = %q, want empty (never auto-inferred)", cfg.Subdir)
		}
		if cfg.Display == "" {
			t.Error("expected Display to be populated")
		}
	})

	t.Run("preserves and cleans explicit Subdir", func(t *testing.T) {
		fixer := New(&mockRegistry{})
		cfg, err := fixer.Fix(&storage.RepoConfig{
			Repo:   "https://example.com/user/repo",
			Subdir: " /pkg/sub/ ",
		})
		if err != nil {
			t.Fatalf("Fix() error = %v", err)
		}
		if cfg.Subdir != "pkg/sub" {
			t.Errorf("Subdir = %q, want pkg/sub", cfg.Subdir)
		}
	})

	t.Run("propagates Normalize error", func(t *testing.T) {
		wantErr := errors.New("bad provider config")
		fixer := New(&mockRegistry{err: wantErr})
		_, err := fixer.Fix(&storage.RepoConfig{Repo: "https://example.com/user/repo"})
		if !errors.Is(err, wantErr) {
			t.Fatalf("Fix() error = %v, want %v", err, wantErr)
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		fixer := New()
		cases := []struct {
			name    string
			cfg     *storage.RepoConfig
			wantErr error
		}{
			{name: "nil config", cfg: nil, wantErr: ErrNilConfig},
			{name: "empty repo", cfg: &storage.RepoConfig{}, wantErr: ErrRepoRequired},
			{name: "invalid URL", cfg: &storage.RepoConfig{Repo: "not-a-url"}, wantErr: ErrInvalidRepoURL},
			{name: "malformed URL", cfg: &storage.RepoConfig{Repo: "https://[::1"}, wantErr: ErrInvalidRepoURL},
			{name: "non-https repo", cfg: &storage.RepoConfig{Repo: "http://other.example/repo", VCS: "git", Display: "a b c"}, wantErr: ErrInvalidRepoFormat},
			{name: "repo with whitespace", cfg: &storage.RepoConfig{Repo: "https://other.example/my repo", VCS: "git", Display: "a b c"}, wantErr: ErrInvalidRepoFormat},
			{name: "missing display", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git"}, wantErr: ErrDisplayRequired},
			{name: "display fewer than 3 fields", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "home dir"}, wantErr: ErrInvalidDisplayFormat},
			{name: "subdir parent traversal", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: "../evil"}, wantErr: ErrSubdirInvalidSegment},
			{name: "subdir dot segment", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: "pkg/."}, wantErr: ErrSubdirInvalidSegment},
			{name: "subdir whitespace", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: "a b"}, wantErr: ErrSubdirWhitespace},
			{name: "subdir empty segment", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: "a//b"}, wantErr: ErrSubdirInvalidSegment},
			{name: "subdir backslash", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: `a\b`}, wantErr: ErrSubdirBackslash},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := fixer.Fix(tc.cfg)
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("Fix() error = %v, want %v", err, tc.wantErr)
				}
			})
		}
	})

	t.Run("expands single-URL Display via matching registry while preserving mod Repo", func(t *testing.T) {
		fixer := New(&mockRegistry{})
		cfg, err := fixer.Fix(&storage.RepoConfig{
			Repo:    "https://asia-east1-go.pkg.dev/my-project/go-modules",
			VCS:     "mod",
			Display: "https://example.com/user/repo.git",
		})
		if err != nil {
			t.Fatalf("Fix() error = %v", err)
		}
		if cfg.Repo != "https://asia-east1-go.pkg.dev/my-project/go-modules" {
			t.Errorf("Repo = %q, want mod proxy URL preserved", cfg.Repo)
		}
		if cfg.VCS != "mod" {
			t.Errorf("VCS = %q, want mod", cfg.VCS)
		}
		wantDisplay := "https://example.com/user/repo https://example.com/user/repo{/dir} https://example.com/user/repo{/dir}/{file}#{line}"
		if cfg.Display != wantDisplay {
			t.Errorf("Display = %q, want %q", cfg.Display, wantDisplay)
		}
	})

	t.Run("preserves explicit 3-part Display unchanged", func(t *testing.T) {
		fixer := New(&mockRegistry{})
		wantDisplay := "https://example.com/user/repo https://example.com/user/repo/tree/dev{/dir} https://example.com/user/repo/blob/dev{/dir}/{file}#L{line}"
		cfg, err := fixer.Fix(&storage.RepoConfig{
			Repo:    "https://asia-east1-go.pkg.dev/my-project/go-modules",
			VCS:     "mod",
			Display: wantDisplay,
		})
		if err != nil {
			t.Fatalf("Fix() error = %v", err)
		}
		if cfg.Display != wantDisplay {
			t.Errorf("Display = %q, want %q", cfg.Display, wantDisplay)
		}
	})

	t.Run("unrecognized single-URL Display returns ErrInvalidDisplayFormat", func(t *testing.T) {
		fixer := New(&mockRegistry{})
		_, err := fixer.Fix(&storage.RepoConfig{
			Repo:    "https://asia-east1-go.pkg.dev/my-project/go-modules",
			VCS:     "mod",
			Display: "https://unknown.example/user/repo",
		})
		if !errors.Is(err, ErrInvalidDisplayFormat) {
			t.Fatalf("Fix() error = %v, want %v", err, ErrInvalidDisplayFormat)
		}
	})
}
