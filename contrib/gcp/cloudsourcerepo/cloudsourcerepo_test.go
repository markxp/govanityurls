package cloudsourcerepo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/markxp/govanityurls/storage"
	"google.golang.org/api/option"
)

var csrVCSRe = regexp.MustCompile(`^(git|mod)$`)

func TestNewRegistryValidation(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name      string
		projectID string
		opts      []Option
	}{
		{name: "empty projectID", projectID: ""},
		{name: "whitespace projectID", projectID: "   "},
		{name: "projectID with whitespace", projectID: "my project"},
		{name: "dot projectID", projectID: ".."},
		{name: "empty branch", projectID: "my-proj", opts: []Option{WithBranch("")}},
		{name: "branch with whitespace", projectID: "my-proj", opts: []Option{WithBranch("main branch")}},
		{name: "branch with colon", projectID: "my-proj", opts: []Option{WithBranch("bad:branch")}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := append(tc.opts, WithClientOptions(option.WithoutAuthentication()))
			if _, err := NewRegistry(ctx, tc.projectID, opts...); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestRegistry_Match(t *testing.T) {
	reg, err := NewRegistry(context.Background(), "my-proj", WithClientOptions(option.WithoutAuthentication()))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}

	tests := []struct {
		url  string
		want bool
	}{
		{"https://source.developers.google.com/p/proj/r/repo", true},
		{"https://source.cloud.google.com/proj/repo", true},
		{"https://SOURCE.CLOUD.GOOGLE.COM/proj/repo", true},
		{"http://source.developers.google.com/p/proj/r/repo", false},
		{"https://github.com/user/repo", false},
		{"not-a-url", false},
	}

	for _, tc := range tests {
		if got := reg.Match(tc.url); got != tc.want {
			t.Errorf("Match(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestRegistry_Normalize(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		branch      string
		cfg         *storage.RepoConfig
		wantRepo    string
		wantVCS     string
		wantDisplay string
		wantSubdir  string
		wantErr     bool
	}{
		{
			name:        "standard git clone URL",
			cfg:         &storage.RepoConfig{Repo: "https://source.developers.google.com/p/project/r/my-repo"},
			wantRepo:    "https://source.developers.google.com/p/project/r/my-repo",
			wantVCS:     "git",
			wantDisplay: "https://source.cloud.google.com/project/my-repo https://source.cloud.google.com/project/my-repo/+/main:{dir} https://source.cloud.google.com/project/my-repo/+/main:{dir}/{file}#L{line}",
		},
		{
			name:        "multi-segment repository name",
			cfg:         &storage.RepoConfig{Repo: "https://source.developers.google.com/p/project/r/team/sub/my-repo"},
			wantRepo:    "https://source.developers.google.com/p/project/r/team/sub/my-repo",
			wantVCS:     "git",
			wantDisplay: "https://source.cloud.google.com/project/team/sub/my-repo https://source.cloud.google.com/project/team/sub/my-repo/+/main:{dir} https://source.cloud.google.com/project/team/sub/my-repo/+/main:{dir}/{file}#L{line}",
		},
		{
			name:        "strips .git suffix and trailing slash",
			cfg:         &storage.RepoConfig{Repo: "https://source.developers.google.com/p/project/r/my-repo.git/"},
			wantRepo:    "https://source.developers.google.com/p/project/r/my-repo",
			wantVCS:     "git",
			wantDisplay: "https://source.cloud.google.com/project/my-repo https://source.cloud.google.com/project/my-repo/+/main:{dir} https://source.cloud.google.com/project/my-repo/+/main:{dir}/{file}#L{line}",
		},
		{
			name:        "normalizes Console UI URL with /+/ revision suffix",
			cfg:         &storage.RepoConfig{Repo: "https://source.cloud.google.com/project/my-repo/+/main:pkg/foo.go"},
			wantRepo:    "https://source.developers.google.com/p/project/r/my-repo",
			wantVCS:     "git",
			wantDisplay: "https://source.cloud.google.com/project/my-repo https://source.cloud.google.com/project/my-repo/+/main:{dir} https://source.cloud.google.com/project/my-repo/+/main:{dir}/{file}#L{line}",
		},
		{
			name:        "normalizes Console URL using /p/proj/r/repo syntax and custom branch",
			branch:      "dev",
			cfg:         &storage.RepoConfig{Repo: "https://source.cloud.google.com/p/project/r/my-repo", VCS: "mod"},
			wantRepo:    "https://source.developers.google.com/p/project/r/my-repo",
			wantVCS:     "mod",
			wantDisplay: "https://source.cloud.google.com/project/my-repo https://source.cloud.google.com/project/my-repo/+/dev:{dir} https://source.cloud.google.com/project/my-repo/+/dev:{dir}/{file}#L{line}",
		},
		{
			name:        "explicit Subdir prefixes Display dir templates without inferring empty Subdir",
			cfg:         &storage.RepoConfig{Repo: "https://source.developers.google.com/p/project/r/my-repo", Subdir: "pkg/sub"},
			wantRepo:    "https://source.developers.google.com/p/project/r/my-repo",
			wantVCS:     "git",
			wantDisplay: "https://source.cloud.google.com/project/my-repo https://source.cloud.google.com/project/my-repo/+/main:pkg/sub{/dir} https://source.cloud.google.com/project/my-repo/+/main:pkg/sub{/dir}/{file}#L{line}",
			wantSubdir:  "pkg/sub",
		},
		{
			name:    "unsupported VCS rejected",
			cfg:     &storage.RepoConfig{Repo: "https://source.developers.google.com/p/project/r/my-repo", VCS: "hg"},
			wantErr: true,
		},
		{
			name:    "malformed git path missing /r/",
			cfg:     &storage.RepoConfig{Repo: "https://source.developers.google.com/p/project/no-r"},
			wantErr: true,
		},
		{
			name:    "malformed console path with single segment",
			cfg:     &storage.RepoConfig{Repo: "https://source.cloud.google.com/only-proj"},
			wantErr: true,
		},
		{
			name:    "malformed URL with query",
			cfg:     &storage.RepoConfig{Repo: "https://source.cloud.google.com/proj/repo?foo=bar"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var opts []Option
			opts = append(opts, WithClientOptions(option.WithoutAuthentication()))
			if tc.branch != "" {
				opts = append(opts, WithBranch(tc.branch))
			}
			reg, err := NewRegistry(ctx, "project", opts...)
			if err != nil {
				t.Fatalf("NewRegistry: %v", err)
			}

			err = reg.Normalize(tc.cfg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Normalize() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}

			if tc.cfg.Repo != tc.wantRepo {
				t.Errorf("Repo = %q, want %q", tc.cfg.Repo, tc.wantRepo)
			}
			if tc.cfg.VCS != tc.wantVCS || !csrVCSRe.MatchString(tc.cfg.VCS) {
				t.Errorf("VCS = %q, want %q", tc.cfg.VCS, tc.wantVCS)
			}
			if tc.cfg.Display != tc.wantDisplay {
				t.Errorf("Display = %q, want %q", tc.cfg.Display, tc.wantDisplay)
			}
			if tc.cfg.Subdir != tc.wantSubdir {
				t.Errorf("Subdir = %q, want %q", tc.cfg.Subdir, tc.wantSubdir)
			}
		})
	}
}

func TestRegistry_Resolve(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/projects/my-proj/repos/found-repo":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"name": "projects/my-proj/repos/found-repo",
				"url":  "https://source.developers.google.com/p/my-proj/r/found-repo",
			})
		case "/v1/projects/my-proj/repos/missing-repo":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{
					"code":    404,
					"message": "Requested entity was not found.",
				},
			})
		case "/v1/projects/my-proj/repos/issue-404":
			// Regression check: error body/resource mentioning "404" with HTTP 403 must NOT map to not-found.
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{
					"code":    403,
					"message": "Permission denied accessing projects/my-proj/repos/issue-404",
				},
			})
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	reg, err := NewRegistry(
		context.Background(),
		"my-proj",
		WithClientOptions(option.WithEndpoint(srv.URL), option.WithoutAuthentication()),
	)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}

	t.Run("200 OK returns normalized RepoConfig", func(t *testing.T) {
		cfg, err := reg.Resolve(context.Background(), "/found-repo")
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		if cfg == nil {
			t.Fatal("expected non-nil config")
		}
		if cfg.Repo != "https://source.developers.google.com/p/my-proj/r/found-repo" {
			t.Errorf("Repo = %q", cfg.Repo)
		}
		if cfg.VCS != "git" {
			t.Errorf("VCS = %q, want git", cfg.VCS)
		}
		if cfg.Subdir != "" {
			t.Errorf("Subdir = %q, want empty", cfg.Subdir)
		}
	})

	t.Run("404 Not Found returns nil config and nil error", func(t *testing.T) {
		cfg, err := reg.Resolve(context.Background(), "missing-repo")
		if err != nil {
			t.Fatalf("expected nil error on 404, got %v", err)
		}
		if cfg != nil {
			t.Errorf("expected nil config on 404, got %+v", cfg)
		}
	})

	t.Run("403 on repo named issue-404 propagates error instead of treating as 404", func(t *testing.T) {
		cfg, err := reg.Resolve(context.Background(), "issue-404")
		if err == nil {
			t.Fatal("expected error on HTTP 403, got nil")
		}
		if cfg != nil {
			t.Errorf("expected nil config on error, got %+v", cfg)
		}
	})

	t.Run("canceled context stops request", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := reg.Resolve(ctx, "found-repo"); err == nil {
			t.Fatal("expected error for canceled context, got nil")
		}
	})

	t.Run("empty moduleName returns nil, nil", func(t *testing.T) {
		cfg, err := reg.Resolve(context.Background(), " / ")
		if err != nil || cfg != nil {
			t.Errorf("expected (nil, nil), got (%+v, %v)", cfg, err)
		}
	})
}
