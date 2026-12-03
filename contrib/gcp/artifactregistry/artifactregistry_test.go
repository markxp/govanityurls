package artifactregistry

import (
	"errors"
	"testing"

	"github.com/markxp/govanityurls/storage"
)

func TestRegistry_Match(t *testing.T) {
	reg := NewRegistry()

	tests := []struct {
		url  string
		want bool
	}{
		{"https://asia-east1-go.pkg.dev/gocode-vanity-urls/go-modules", true},
		{"https://us-central1-go.pkg.dev/my-project/my-repo/", true},
		{"https://asia-east1-docker.pkg.dev/my-project/my-repo", false},
		{"https://asia-east1-go.pkg.dev/my-project", false},
		{"https://asia-east1-go.pkg.dev/my-project/repo/extra", false},
		{"https://go.pkg.dev/my-project/my-repo", false},
		{"http://asia-east1-go.pkg.dev/my-project/my-repo", false},
		{"https://github.com/user/repo", false},
	}

	for _, tc := range tests {
		if got := reg.Match(tc.url); got != tc.want {
			t.Errorf("Match(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestRegistry_Normalize(t *testing.T) {
	reg := NewRegistry()

	t.Run("normalizes URL and defaults VCS to mod", func(t *testing.T) {
		cfg := &storage.RepoConfig{
			Repo:    "  https://ASIA-EAST1-go.pkg.dev/gocode-vanity-urls/go-modules/ ",
			Display: "https://github.com/legispect/demo",
		}
		if err := reg.Normalize(cfg); err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		if cfg.Repo != "https://asia-east1-go.pkg.dev/gocode-vanity-urls/go-modules" {
			t.Errorf("Repo = %q", cfg.Repo)
		}
		if cfg.VCS != "mod" {
			t.Errorf("VCS = %q, want mod", cfg.VCS)
		}
		if cfg.Display != "https://github.com/legispect/demo" {
			t.Errorf("Display modified unexpectedly: %q", cfg.Display)
		}
	})

	t.Run("rejects non-mod VCS", func(t *testing.T) {
		cfg := &storage.RepoConfig{
			Repo: "https://asia-east1-go.pkg.dev/gocode-vanity-urls/go-modules",
			VCS:  "git",
		}
		if err := reg.Normalize(cfg); !errors.Is(err, ErrUnsupportedVCS) {
			t.Fatalf("Normalize() error = %v, want %v", err, ErrUnsupportedVCS)
		}
	})

	t.Run("rejects subdir", func(t *testing.T) {
		cfg := &storage.RepoConfig{
			Repo:   "https://asia-east1-go.pkg.dev/gocode-vanity-urls/go-modules",
			VCS:    "mod",
			Subdir: "pkg/sub",
		}
		if err := reg.Normalize(cfg); !errors.Is(err, ErrSubdirNotSupported) {
			t.Fatalf("Normalize() error = %v, want %v", err, ErrSubdirNotSupported)
		}
	})
}
