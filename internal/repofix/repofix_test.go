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
		wantErr bool
	}{
		{"valid git", "git", false},
		{"valid hg", "hg", false},
		{"valid svn", "svn", false},
		{"valid bzr", "bzr", false},
		{"valid fossil", "fossil", false},
		{"valid mod", "mod", false},
		{"invalid vcs", "invalid", true},
		{"empty vcs", "", true},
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
			if (err != nil) != tt.wantErr {
				t.Fatalf("Fix() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.vcs != "" && vcsRe.MatchString(tt.vcs) == tt.wantErr {
				t.Errorf("vcsRe.MatchString(%q) = %v, want %v", tt.vcs, !tt.wantErr, !tt.wantErr)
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
			name string
			cfg  *storage.RepoConfig
		}{
			{name: "nil config", cfg: nil},
			{name: "empty repo", cfg: &storage.RepoConfig{}},
			{name: "invalid URL", cfg: &storage.RepoConfig{Repo: "not-a-url"}},
			{name: "non-https repo", cfg: &storage.RepoConfig{Repo: "http://other.example/repo", VCS: "git", Display: "a b c"}},
			{name: "repo with whitespace", cfg: &storage.RepoConfig{Repo: "https://other.example/my repo", VCS: "git", Display: "a b c"}},
			{name: "missing display", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git"}},
			{name: "display fewer than 3 fields", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "home dir"}},
			{name: "subdir parent traversal", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: "../evil"}},
			{name: "subdir dot segment", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: "pkg/."}},
			{name: "subdir whitespace", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: "a b"}},
			{name: "subdir empty segment", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: "a//b"}},
			{name: "subdir backslash", cfg: &storage.RepoConfig{Repo: "https://other.example/repo", VCS: "git", Display: "a b c", Subdir: `a\b`}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := fixer.Fix(tc.cfg); err == nil {
					t.Errorf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})
}
