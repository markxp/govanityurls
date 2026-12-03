package govanityurls

import (
	"context"
	"errors"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/markxp/govanityurls/contrib/gcp/cloudsourcerepo"
	"github.com/markxp/govanityurls/contrib/github"
	"github.com/markxp/govanityurls/registry"
	"github.com/markxp/govanityurls/storage"
	"google.golang.org/api/option"
)

type mockStorage struct {
	mu   sync.RWMutex
	data map[string]*storage.RepoConfig
}

func (m *mockStorage) Get(_ context.Context, path string) (*storage.RepoConfig, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if val, ok := m.data[path]; ok {
		return val, nil
	}
	return nil, nil
}

func (m *mockStorage) Set(_ context.Context, path string, config *storage.RepoConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data == nil {
		m.data = make(map[string]*storage.RepoConfig)
	}
	m.data[path] = config
	return nil
}

func (m *mockStorage) Close(_ context.Context) error {
	return nil
}

func (m *mockStorage) ListAll(_ context.Context) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var paths []string
	for k := range m.data {
		paths = append(paths, k)
	}
	return paths, nil
}

func (m *mockStorage) Delete(_ context.Context, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, path)
	return nil
}

type mockFallbackResolver struct {
	repos map[string]string
	err   error
}

func (m *mockFallbackResolver) Resolve(_ context.Context, moduleName string) (*storage.RepoConfig, error) {
	if m.err != nil {
		return nil, m.err
	}
	if repoURL, ok := m.repos[moduleName]; ok {
		return &storage.RepoConfig{Repo: repoURL}, nil
	}
	return nil, nil
}

type stubTaskSubmitter struct{}

func (s *stubTaskSubmitter) CreateTask(context.Context, *WriteConfigPayload) error { return nil }
func (s *stubTaskSubmitter) Close(context.Context) error                           { return nil }

func newTestServer(store storage.Storage, resolver registry.FallbackResolver, extraReg registry.Registry, submitter TaskSubmitter, cacheMaxAge int) *http.ServeMux {
	ghReg, err := github.NewRegistry()
	if err != nil {
		panic(err)
	}
	regs := []registry.Registry{ghReg}
	if extraReg != nil {
		regs = append(regs, extraReg)
	}

	opts := []AppOption{
		WithHost("example.com"),
		WithRegistries(regs...),
	}
	if cacheMaxAge > 0 {
		opts = append(opts, WithCacheMaxAge(cacheMaxAge))
	}
	if resolver != nil {
		opts = append(opts, WithFallback(resolver))
	}
	if submitter != nil {
		opts = append(opts, WithTaskSubmitter(submitter))
	}
	app := NewApp(store, opts...)
	mux := http.NewServeMux()
	app.RegisterHandlers(mux)
	return mux
}

func TestHandler(t *testing.T) {
	csrReg, err := cloudsourcerepo.NewRegistry(context.Background(), "test-project", cloudsourcerepo.WithClientOptions(option.WithoutAuthentication()))
	if err != nil {
		t.Fatalf("cloudsourcerepo.NewRegistry: %v", err)
	}

	tests := []struct {
		name       string
		path       string // requested path
		registered map[string]*storage.RepoConfig
		csrRepos   map[string]string
		csrErr     error

		wantStatus int
		goImport   string
		goSource   string
		humanCheck string // string to check for on human page
	}{
		{
			name: "found in storage",
			path: "/portmidi?go-get=1",
			registered: map[string]*storage.RepoConfig{
				"/portmidi": {
					Repo:    "https://github.com/rakyll/portmidi",
					Display: "https://github.com/rakyll/portmidi _ _",
					VCS:     "git",
				},
			},
			wantStatus: http.StatusOK,
			goImport:   "example.com/portmidi git https://github.com/rakyll/portmidi",
			goSource:   "example.com/portmidi https://github.com/rakyll/portmidi _ _",
		},
		{
			name:       "not found anywhere",
			path:       "/404",
			registered: nil,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "found in CSR with go-get=1",
			path:       "/my-repo?go-get=1",
			csrRepos:   map[string]string{"my-repo": "https://source.developers.google.com/p/test-project/r/my-repo"},
			wantStatus: http.StatusOK,
			goImport:   "example.com/my-repo git https://source.developers.google.com/p/test-project/r/my-repo",
			goSource:   "example.com/my-repo https://source.cloud.google.com/test-project/my-repo https://source.cloud.google.com/test-project/my-repo/+/main:{dir} https://source.cloud.google.com/test-project/my-repo/+/main:{dir}/{file}#L{line}",
		},
		{
			name:       "found in CSR with sub-path",
			path:       "/my-repo/subpkg",
			csrRepos:   map[string]string{"my-repo": "https://source.developers.google.com/p/test-project/r/my-repo"},
			wantStatus: http.StatusOK,
			goImport:   "example.com/my-repo git https://source.developers.google.com/p/test-project/r/my-repo",
			humanCheck: "Documentation",
		},
		{
			name:       "fallback resolver error returns 500",
			path:       "/broken-repo?go-get=1",
			csrErr:     errors.New("upstream CSR failure"),
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "with subdir and go-get=1",
			path: "/with-subdir?go-get=1",
			registered: map[string]*storage.RepoConfig{
				"/with-subdir": {
					Repo:    "https://github.com/rakyll/portmidi",
					VCS:     "git",
					Subdir:  "go-pkg",
					Display: "https://github.com/rakyll/portmidi _ _",
				},
			},
			wantStatus: http.StatusOK,
			goImport:   "example.com/with-subdir git https://github.com/rakyll/portmidi go-pkg",
			goSource:   "example.com/with-subdir https://github.com/rakyll/portmidi _ _",
		},
		{
			name: "Scenario 1: /a is module, /b/c is package",
			path: "/a/b/c?go-get=1",
			registered: map[string]*storage.RepoConfig{
				"/a": {Repo: "https://github.com/user/a", VCS: "git"},
			},
			wantStatus: http.StatusOK,
			goImport:   "example.com/a git https://github.com/user/a",
		},
		{
			name: "Scenario 1 (Human): doc link for /a/b/c",
			path: "/a/b/c",
			registered: map[string]*storage.RepoConfig{
				"/a": {Repo: "https://github.com/user/a", VCS: "git"},
			},
			wantStatus: http.StatusOK,
			humanCheck: `href="https://pkg.go.dev/example.com/a/b/c"`,
		},
		{
			name: "Scenario 2: /a/b is module, /c is package",
			path: "/a/b/c?go-get=1",
			registered: map[string]*storage.RepoConfig{
				"/a":   {Repo: "https://github.com/user/a", VCS: "git"},
				"/a/b": {Repo: "https://github.com/user/b", VCS: "git", Subdir: "b"},
			},
			wantStatus: http.StatusOK,
			goImport:   "example.com/a/b git https://github.com/user/b b",
		},
		{
			name: "Scenario 2 (Human): doc link for /a/b/c",
			path: "/a/b/c",
			registered: map[string]*storage.RepoConfig{
				"/a":   {Repo: "https://github.com/user/a", VCS: "git"},
				"/a/b": {Repo: "https://github.com/user/b", VCS: "git", Subdir: "b"},
			},
			wantStatus: http.StatusOK,
			humanCheck: `href="https://pkg.go.dev/example.com/a/b/c"`,
		},
		{
			name: "Scenario 3: /a/b/c is module",
			path: "/a/b/c?go-get=1",
			registered: map[string]*storage.RepoConfig{
				"/a":     {Repo: "https://github.com/user/a", VCS: "git"},
				"/a/b/c": {Repo: "https://github.com/user/c", VCS: "git", Subdir: "b/c"},
			},
			wantStatus: http.StatusOK,
			goImport:   "example.com/a/b/c git https://github.com/user/c b/c",
		},
		{
			name: "human page (no go-get=1)",
			path: "/portmidi",
			registered: map[string]*storage.RepoConfig{
				"/portmidi": {
					Repo:    "https://github.com/rakyll/portmidi",
					Display: "https://github.com/rakyll/portmidi _ _",
					VCS:     "git",
				},
			},
			wantStatus: http.StatusOK,
			humanCheck: "Go Module",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &mockStorage{
				data: map[string]*storage.RepoConfig{},
			}
			maps.Copy(store.data, test.registered)

			resolver := &mockFallbackResolver{repos: test.csrRepos, err: test.csrErr}
			mux := newTestServer(store, resolver, csrReg, nil, 0)
			ts := httptest.NewServer(mux)
			t.Cleanup(ts.Close)

			resp, err := http.Get(ts.URL + test.path)
			if err != nil {
				t.Fatalf("http.Get: %v", err)
			}
			defer resp.Body.Close()

			data, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("io.ReadAll: %v", err)
			}

			if resp.StatusCode != test.wantStatus {
				t.Errorf("status code = %d; want %d", resp.StatusCode, test.wantStatus)
			}
			if test.wantStatus != http.StatusOK {
				return
			}

			if strings.Contains(test.path, "go-get=1") {
				if got := findMeta(data, "go-import"); got != test.goImport {
					t.Errorf("meta go-import = %q; want %q", got, test.goImport)
				}
				if test.goSource != "" {
					if got := findMeta(data, "go-source"); got != test.goSource {
						t.Errorf("meta go-source = %q; want %q", got, test.goSource)
					}
				}
			} else {
				if test.humanCheck != "" && !strings.Contains(string(data), test.humanCheck) {
					t.Errorf("expected human landing page to contain %q, but not found", test.humanCheck)
				}
				if findMeta(data, "go-import") != "" {
					t.Errorf("meta go-import should be empty for human page")
				}
			}

			if len(test.csrRepos) > 0 {
				if cached, err := store.Get(context.Background(), "/my-repo"); err != nil || cached == nil {
					t.Errorf("expected CSR fallback result to be cached under /my-repo, got (%v, %v)", cached, err)
				}
			}
		})
	}
}

func findMeta(data []byte, name string) string {
	tagStart := []byte(`<meta name="` + name + `" content="`)
	i := strings.Index(string(data), string(tagStart))
	if i == -1 {
		return ""
	}
	content := string(data)[i+len(tagStart):]
	before, _, ok := strings.Cut(content, `"`)
	if !ok {
		return ""
	}
	return html.UnescapeString(before)
}

func TestCacheHeader(t *testing.T) {
	store := &mockStorage{data: map[string]*storage.RepoConfig{
		"/portmidi": {Repo: "https://github.com/rakyll/portmidi"},
	}}
	mux := newTestServer(store, nil, nil, nil, 300)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/portmidi")
	if err != nil {
		t.Fatalf("http.Get: %v", err)
	}
	resp.Body.Close()

	want := "public, max-age=300"
	if got := resp.Header.Get("Cache-Control"); got != want {
		t.Errorf("Cache-Control header = %q; want %q", got, want)
	}
}

func TestRegisterShutdownFuncNilTaskClient(t *testing.T) {
	store := &mockStorage{data: map[string]*storage.RepoConfig{}}
	app := NewApp(store, WithHost("example.com"), WithCacheMaxAge(300))

	srv := &http.Server{}
	app.RegisterShutdownFunc(srv)
	if err := srv.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown returned unexpected error: %v", err)
	}
}

func TestHumanPageUsesDisplayHomeOverModProxyRepo(t *testing.T) {
	store := &mockStorage{data: map[string]*storage.RepoConfig{
		"/armod": {
			Repo:    "https://asia-east1-go.pkg.dev/gocode-vanity-urls/go-modules",
			VCS:     "mod",
			Display: "https://github.com/legispect/demo https://github.com/legispect/demo/tree/main{/dir} https://github.com/legispect/demo/blob/main{/dir}/{file}#L{line}",
		},
	}}
	mux := newTestServer(store, nil, nil, nil, 300)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/armod")
	if err != nil {
		t.Fatalf("http.Get: %v", err)
	}
	data, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("io.ReadAll: %v", err)
	}

	body := string(data)
	if !strings.Contains(body, "https://github.com/legispect/demo") {
		t.Errorf("expected human landing page to link to GitHub home URL, got:\n%s", body)
	}
	if strings.Contains(body, "asia-east1-go.pkg.dev") {
		t.Errorf("expected human landing page not to show raw Artifact Registry proxy URL")
	}
}

type customPageRenderer struct{}

func (customPageRenderer) RenderIndex(w io.Writer, data IndexData) error {
	_, err := io.WriteString(w, "custom-index:"+data.Host+":"+strings.Join(data.Paths, ","))
	return err
}

func (customPageRenderer) RenderAdminForm(w io.Writer, data AdminFormData) error {
	_, err := io.WriteString(w, "custom-admin:"+data.Host+":"+data.Path)
	return err
}

func (customPageRenderer) RenderVanityPage(w io.Writer, data VanityPageData) error {
	_, err := io.WriteString(w, "custom-vanity:"+data.Import+":"+data.Repo)
	return err
}

func TestWithPageRenderer(t *testing.T) {
	store := &mockStorage{data: map[string]*storage.RepoConfig{
		"/custom": {
			Repo:    "https://github.com/user/custom",
			VCS:     "git",
			Display: "https://github.com/user/custom https://github.com/user/custom/tree/main{/dir} https://github.com/user/custom/blob/main{/dir}/{file}#L{line}",
		},
	}}
	app := NewApp(
		store,
		WithHost("example.com"),
		WithPageRenderer(customPageRenderer{}),
		WithPageRenderer(nil), // nil must be ignored cleanly
	)
	mux := http.NewServeMux()
	app.RegisterHandlers(mux)

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	tests := []struct {
		path string
		want string
	}{
		{path: "/", want: "custom-index:example.com:/custom"},
		{path: "/_admin", want: "custom-admin:example.com:"},
		{path: "/custom", want: "custom-vanity:example.com/custom:https://github.com/user/custom"},
	}

	for _, tc := range tests {
		resp, err := http.Get(ts.URL + tc.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("read %s: %v", tc.path, err)
		}
		if got := string(data); got != tc.want {
			t.Errorf("GET %s = %q, want %q", tc.path, got, tc.want)
		}
	}

	resp, err := http.Get(ts.URL + "/custom?go-get=1")
	if err != nil {
		t.Fatalf("GET /custom?go-get=1: %v", err)
	}
	data, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read ?go-get=1: %v", err)
	}
	if got := findMeta(data, "go-import"); got != "example.com/custom git https://github.com/user/custom" {
		t.Errorf("go-import meta = %q, want built-in go-get output preserved", got)
	}
}
