package repofix

import (
	"testing"

	"github.com/markxp/govanityurls/storage"
)

type mockRegistry struct{}

func (r *mockRegistry) ServerName() string { return "example.com" }
func (r *mockRegistry) VCS() string        { return "git" }
func (r *mockRegistry) Display(importPath, repo string) string {
	return "https://example.com/user/repo https://example.com/user/repo{/dir} https://example.com/user/repo{/dir}/{file}#{line}"
}
func (r *mockRegistry) Subdir(importPath, repo string) string { return "mock" }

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
				Repo:    "https://example.com/repo",
				VCS:     tt.vcs,
				Display: "home dir file",
			}
			_, err := fixer.Fix("example.com/repo", config)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Fix() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.vcs != "" && vcsRe.MatchString(tt.vcs) == tt.wantErr {
				t.Errorf("vcsRe.MatchString(%q) = %v, want %v", tt.vcs, !tt.wantErr, !tt.wantErr)
			}
		})
	}
}

func TestFixer_AutoPopulateAndErrors(t *testing.T) {
	t.Run("auto-populates missing fields from matching registry", func(t *testing.T) {
		fixer := New(nil, &mockRegistry{})
		cfg, err := fixer.Fix("vanity.example.com/repo", &storage.RepoConfig{
			Repo: "https://example.com/user/repo",
		})
		if err != nil {
			t.Fatalf("Fix() error = %v", err)
		}
		if cfg.VCS != "git" {
			t.Errorf("VCS = %q, want git", cfg.VCS)
		}
		if cfg.Subdir != "mock" {
			t.Errorf("Subdir = %q, want mock", cfg.Subdir)
		}
		if cfg.Display == "" {
			t.Error("expected Display to be populated")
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
			{name: "non-https repo", cfg: &storage.RepoConfig{Repo: "http://example.com/repo", VCS: "git", Display: "a b c"}},
			{name: "missing display", cfg: &storage.RepoConfig{Repo: "https://example.com/repo", VCS: "git"}},
			{name: "display fewer than 3 fields", cfg: &storage.RepoConfig{Repo: "https://example.com/repo", VCS: "git", Display: "home dir"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := fixer.Fix("example.com/repo", tc.cfg); err == nil {
					t.Errorf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})
}

func TestExtractSubdir(t *testing.T) {
	tests := []struct {
		importPath string
		repo       string
		want       string
	}{
		{"vanity.com/my-repo/pkg/util", "https://github.com/user/my-repo", "pkg/util"},
		{"vanity.com/my-repo/pkg/util", "https://github.com/user/my-repo.git", "pkg/util"},
		{"vanity.com/my-repo/pkg/util", "https://github.com/user/my-repo/", "pkg/util"},
		{"vanity.com/my-repo", "https://github.com/user/my-repo", ""},
		{"vanity.com/my-repo-special/pkg", "https://github.com/user/my-repo", ""},
	}
	for _, tt := range tests {
		if got := ExtractSubdir(tt.importPath, tt.repo); got != tt.want {
			t.Errorf("ExtractSubdir(%q, %q) = %q, want %q", tt.importPath, tt.repo, got, tt.want)
		}
	}
}
