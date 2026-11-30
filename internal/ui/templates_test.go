package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestRenderTemplatesBaseline(t *testing.T) {
	cases := []struct {
		name   string
		render func() (string, error)
	}{
		{
			name: "index",
			render: func() (string, error) {
				var buf bytes.Buffer
				err := RenderIndex(&buf, IndexData{Host: "example.com", Paths: []string{"/mod"}})
				return buf.String(), err
			},
		},
		{
			name: "admin",
			render: func() (string, error) {
				var buf bytes.Buffer
				err := RenderAdminForm(&buf, AdminFormData{Host: "example.com"})
				return buf.String(), err
			},
		},
		{
			name: "vanity",
			render: func() (string, error) {
				var buf bytes.Buffer
				err := RenderVanityPage(&buf, VanityPageData{
					Import: "example.com/mod",
					Repo:   "https://github.com/user/mod",
				})
				return buf.String(), err
			},
		},
	}

	forbidden := []string{
		"@import",
		"fonts.googleapis.com",
		"fonts.gstatic.com",
		"<script",
		"backdrop-filter",
	}
	required := []string{
		`<html lang="en">`,
		`<meta name="color-scheme" content="light dark">`,
		`color-scheme: light dark;`,
		`--md-sys-typescale-font-plain: system-ui`,
		`light-dark(`,
		`<main`,
		`min-block-size: 48px`,
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html, err := tc.render()
			if err != nil {
				t.Fatalf("render failed: %v", err)
			}
			for _, bad := range forbidden {
				if strings.Contains(html, bad) {
					t.Errorf("rendered %s HTML contains disallowed external or heavy asset %q", tc.name, bad)
				}
			}
			for _, want := range required {
				if !strings.Contains(html, want) {
					t.Errorf("rendered %s HTML missing required M3/a11y baseline %q", tc.name, want)
				}
			}
		})
	}
}

func TestRenderIndex(t *testing.T) {
	t.Run("lists paths with list semantics", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderIndex(&buf, IndexData{
			Host:  "go.example.com",
			Paths: []string{"alpha", "beta"},
		}); err != nil {
			t.Fatalf("RenderIndex: %v", err)
		}
		out := buf.String()
		if !strings.Contains(out, `<ul class="module-list" role="list">`) {
			t.Errorf("expected role=list on module list")
		}
		if !strings.Contains(out, `href="https://pkg.go.dev/go.example.com/alpha"`) {
			t.Errorf("expected alpha pkg.go.dev link")
		}
		if !strings.Contains(out, `aria-label="Administration"`) {
			t.Errorf("expected labeled administration nav landmark")
		}
	})

	t.Run("empty state", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderIndex(&buf, IndexData{Host: "go.example.com"}); err != nil {
			t.Fatalf("RenderIndex: %v", err)
		}
		if !strings.Contains(buf.String(), "No modules found.") {
			t.Errorf("expected empty state message")
		}
	})
}

func TestRenderAdminForm(t *testing.T) {
	var buf bytes.Buffer
	err := RenderAdminForm(&buf, AdminFormData{
		Host:    "go.example.com",
		Message: "Saved!",
		Path:    "mono/sub",
		Repo:    "https://github.com/user/mono",
		VCS:     "mod",
		Display: "home dir file",
		Subdir:  "sub",
	})
	if err != nil {
		t.Fatalf("RenderAdminForm: %v", err)
	}
	out := buf.String()

	checks := []string{
		`value="mono/sub"`,
		`value="https://github.com/user/mono"`,
		`<option value="mod" selected>`,
		`<option value="git"`,
		`<option value="hg"`,
		`<option value="svn"`,
		`<option value="bzr"`,
		`<option value="fossil"`,
		`aria-describedby="path-help"`,
		`aria-describedby="display-help"`,
		`aria-describedby="subdir-help"`,
		`autocorrect="off"`,
		`role="status"`,
		`Saved!`,
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("RenderAdminForm output missing %q", want)
		}
	}
}

func TestRenderVanityPage(t *testing.T) {
	t.Run("omits go-import meta tags and handles empty subpath", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderVanityPage(&buf, VanityPageData{
			Import: "example.com/pkg",
			Repo:   "https://github.com/user/pkg",
		}); err != nil {
			t.Fatalf("RenderVanityPage: %v", err)
		}
		out := buf.String()
		if strings.Contains(out, "go-import") || strings.Contains(out, "go-source") {
			t.Errorf("human landing page must not contain go-import/go-source meta tags")
		}
		if !strings.Contains(out, `href="https://pkg.go.dev/example.com/pkg"`) {
			t.Errorf("expected doc link without trailing slash, got:\n%s", out)
		}
	})

	t.Run("appends subpath to documentation link", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderVanityPage(&buf, VanityPageData{
			Import:  "example.com/a",
			Subpath: "b/c",
			Repo:    "https://github.com/user/a",
		}); err != nil {
			t.Fatalf("RenderVanityPage: %v", err)
		}
		if !strings.Contains(buf.String(), `href="https://pkg.go.dev/example.com/a/b/c"`) {
			t.Errorf("expected doc link with subpath")
		}
	})
}
