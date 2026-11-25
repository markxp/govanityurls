package bitbucket

import (
	"regexp"
	"testing"

	"github.com/markxp/govanityurls/storage"
)

var vcsRe = regexp.MustCompile(`^(git|hg|svn|bzr|fossil|mod)$`)

func TestNewRegistryValidation(t *testing.T) {
	cases := []struct {
		name string
		opts []Option
	}{
		{name: "empty branch", opts: []Option{WithBranch("")}},
		{name: "branch with space", opts: []Option{WithBranch("bad branch")}},
		{name: "unsupported vcs", opts: []Option{WithVCS("mod")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewRegistry(tc.opts...); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestRegistry_MatchAndNormalize(t *testing.T) {
	tests := []struct {
		name       string
		opts       []Option
		cfg        *storage.RepoConfig
		wantRepo   string
		wantVCS    string
		wantDisp   string
		wantSubdir string
		wantErr    bool
	}{
		{
			name:     "default branch and git",
			cfg:      &storage.RepoConfig{Repo: "https://bitbucket.org/user/my-repo"},
			wantRepo: "https://bitbucket.org/user/my-repo",
			wantVCS:  "git",
			wantDisp: "https://bitbucket.org/user/my-repo https://bitbucket.org/user/my-repo/src/main{/dir} https://bitbucket.org/user/my-repo/src/main{/dir}/{file}#lines-{line}",
		},
		{
			name:     "custom branch and hg vcs",
			opts:     []Option{WithBranch("dev"), WithVCS("hg")},
			cfg:      &storage.RepoConfig{Repo: "https://bitbucket.org/user/my-repo"},
			wantRepo: "https://bitbucket.org/user/my-repo",
			wantVCS:  "hg",
			wantDisp: "https://bitbucket.org/user/my-repo https://bitbucket.org/user/my-repo/src/dev{/dir} https://bitbucket.org/user/my-repo/src/dev{/dir}/{file}#lines-{line}",
		},
		{
			name:     "strips .git suffix and trailing slash",
			cfg:      &storage.RepoConfig{Repo: "https://bitbucket.org/user/my-repo.git/"},
			wantRepo: "https://bitbucket.org/user/my-repo",
			wantVCS:  "git",
			wantDisp: "https://bitbucket.org/user/my-repo https://bitbucket.org/user/my-repo/src/main{/dir} https://bitbucket.org/user/my-repo/src/main{/dir}/{file}#lines-{line}",
		},
		{
			name:       "explicit Subdir updates Display without inferring empty Subdir",
			cfg:        &storage.RepoConfig{Repo: "https://bitbucket.org/user/my-repo", Subdir: "pkg/util"},
			wantRepo:   "https://bitbucket.org/user/my-repo",
			wantVCS:    "git",
			wantDisp:   "https://bitbucket.org/user/my-repo https://bitbucket.org/user/my-repo/src/main/pkg/util{/dir} https://bitbucket.org/user/my-repo/src/main/pkg/util{/dir}/{file}#lines-{line}",
			wantSubdir: "pkg/util",
		},
		{
			name:    "missing repo name segment",
			cfg:     &storage.RepoConfig{Repo: "https://bitbucket.org/only-user"},
			wantErr: true,
		},
		{
			name:    "extra path segments rejected",
			cfg:     &storage.RepoConfig{Repo: "https://bitbucket.org/user/my-repo/src/main"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := NewRegistry(tt.opts...)
			if err != nil {
				t.Fatalf("NewRegistry: %v", err)
			}

			if !r.Match(tt.cfg.Repo) {
				t.Errorf("Match(%q) = false, want true", tt.cfg.Repo)
			}

			err = r.Normalize(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Normalize() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			if tt.cfg.Repo != tt.wantRepo {
				t.Errorf("Repo = %q, want %q", tt.cfg.Repo, tt.wantRepo)
			}
			if tt.cfg.VCS != tt.wantVCS || !vcsRe.MatchString(tt.cfg.VCS) {
				t.Errorf("VCS = %q, want %q", tt.cfg.VCS, tt.wantVCS)
			}
			if tt.cfg.Display != tt.wantDisp {
				t.Errorf("Display = %q, want %q", tt.cfg.Display, tt.wantDisp)
			}
			if tt.cfg.Subdir != tt.wantSubdir {
				t.Errorf("Subdir = %q, want %q", tt.cfg.Subdir, tt.wantSubdir)
			}
		})
	}
}
