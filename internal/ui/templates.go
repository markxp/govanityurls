// Package ui renders the human-facing HTML pages (module index, admin
// registration form, and browser landing page).
package ui

import (
	"html/template"
	"io"
)

// IndexData holds the template parameters for the root module listing page.
type IndexData struct {
	Host  string
	Paths []string
}

// AdminFormData holds the template parameters for the module registration page.
type AdminFormData struct {
	Host    string
	Message string
	Path    string
	Repo    string
	VCS     string
	Display string
	Subdir  string
}

// VanityPageData holds the template parameters for the human-facing module landing page.
type VanityPageData struct {
	Import  string
	Subpath string
	Repo    string
}

// RenderIndex renders the module directory index page to w.
func RenderIndex(w io.Writer, data IndexData) error {
	return indexTmpl.Execute(w, data)
}

// RenderAdminForm renders the administrative module registration form to w.
func RenderAdminForm(w io.Writer, data AdminFormData) error {
	return registerRepoTmpl.Execute(w, data)
}

// RenderVanityPage renders the human-facing HTML landing page for a Go module.
func RenderVanityPage(w io.Writer, data VanityPageData) error {
	return vanityPageTmpl.Execute(w, data)
}

// Material Design 3 CSS design tokens using system font stacks (zero external fonts,
// zero @import render blocking) and adaptive light/dark color schemes.
const styleCSS = `
:root {
  --md-sys-typescale-font-plain: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  --md-sys-typescale-font-mono: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;

  --md-sys-shape-corner-small: 8px;
  --md-sys-shape-corner-medium: 12px;
  --md-sys-shape-corner-large: 16px;
  --md-sys-shape-corner-full: 9999px;

  --md-light-surface: #fbf8ff;
  --md-light-surface-container-low: #f5f2fa;
  --md-light-surface-container: #efecf4;
  --md-light-surface-container-high: #e9e6ef;
  --md-light-on-surface: #1b1b21;
  --md-light-on-surface-variant: #46464f;
  --md-light-primary: #4153b4;
  --md-light-on-primary: #ffffff;
  --md-light-primary-container: #dee1ff;
  --md-light-on-primary-container: #142376;
  --md-light-secondary-container: #e1e1f9;
  --md-light-on-secondary-container: #191b2c;
  --md-light-outline: #747683;
  --md-light-outline-variant: #c6c5d0;
  --md-light-error: #ba1a1a;
  --md-light-success-container: #ccebd8;
  --md-light-on-success-container: #063b22;
  --md-light-code-bg: #ececf5;
  --md-light-code-fg: #1a2b6d;

  --md-dark-surface: #12131a;
  --md-dark-surface-container-low: #1a1b23;
  --md-dark-surface-container: #1e1f27;
  --md-dark-surface-container-high: #282a32;
  --md-dark-on-surface: #e4e1e9;
  --md-dark-on-surface-variant: #c7c5d0;
  --md-dark-primary: #bac3ff;
  --md-dark-on-primary: #10237d;
  --md-dark-primary-container: #283b9b;
  --md-dark-on-primary-container: #dee1ff;
  --md-dark-secondary-container: #414559;
  --md-dark-on-secondary-container: #e1e1f9;
  --md-dark-outline: #90909a;
  --md-dark-outline-variant: #46464f;
  --md-dark-error: #ffb4ab;
  --md-dark-success-container: #124f31;
  --md-dark-on-success-container: #ccebd8;
  --md-dark-code-bg: #13151e;
  --md-dark-code-fg: #9bd0ff;

  --md-sys-color-surface: var(--md-light-surface);
  --md-sys-color-surface-container-low: var(--md-light-surface-container-low);
  --md-sys-color-surface-container: var(--md-light-surface-container);
  --md-sys-color-surface-container-high: var(--md-light-surface-container-high);
  --md-sys-color-on-surface: var(--md-light-on-surface);
  --md-sys-color-on-surface-variant: var(--md-light-on-surface-variant);
  --md-sys-color-primary: var(--md-light-primary);
  --md-sys-color-on-primary: var(--md-light-on-primary);
  --md-sys-color-primary-container: var(--md-light-primary-container);
  --md-sys-color-on-primary-container: var(--md-light-on-primary-container);
  --md-sys-color-secondary-container: var(--md-light-secondary-container);
  --md-sys-color-on-secondary-container: var(--md-light-on-secondary-container);
  --md-sys-color-outline: var(--md-light-outline);
  --md-sys-color-outline-variant: var(--md-light-outline-variant);
  --md-sys-color-error: var(--md-light-error);
  --md-sys-color-success-container: var(--md-light-success-container);
  --md-sys-color-on-success-container: var(--md-light-on-success-container);
  --md-sys-color-code-bg: var(--md-light-code-bg);
  --md-sys-color-code-fg: var(--md-light-code-fg);

  color-scheme: light dark;
  accent-color: var(--md-sys-color-primary);
}

@media (prefers-color-scheme: dark) {
  :root {
    --md-sys-color-surface: var(--md-dark-surface);
    --md-sys-color-surface-container-low: var(--md-dark-surface-container-low);
    --md-sys-color-surface-container: var(--md-dark-surface-container);
    --md-sys-color-surface-container-high: var(--md-dark-surface-container-high);
    --md-sys-color-on-surface: var(--md-dark-on-surface);
    --md-sys-color-on-surface-variant: var(--md-dark-on-surface-variant);
    --md-sys-color-primary: var(--md-dark-primary);
    --md-sys-color-on-primary: var(--md-dark-on-primary);
    --md-sys-color-primary-container: var(--md-dark-primary-container);
    --md-sys-color-on-primary-container: var(--md-dark-on-primary-container);
    --md-sys-color-secondary-container: var(--md-dark-secondary-container);
    --md-sys-color-on-secondary-container: var(--md-dark-on-secondary-container);
    --md-sys-color-outline: var(--md-dark-outline);
    --md-sys-color-outline-variant: var(--md-dark-outline-variant);
    --md-sys-color-error: var(--md-dark-error);
    --md-sys-color-success-container: var(--md-dark-success-container);
    --md-sys-color-on-success-container: var(--md-dark-on-success-container);
    --md-sys-color-code-bg: var(--md-dark-code-bg);
    --md-sys-color-code-fg: var(--md-dark-code-fg);
  }
}

@supports (color: light-dark(white, black)) {
  :root {
    --md-sys-color-surface: light-dark(var(--md-light-surface), var(--md-dark-surface));
    --md-sys-color-surface-container-low: light-dark(var(--md-light-surface-container-low), var(--md-dark-surface-container-low));
    --md-sys-color-surface-container: light-dark(var(--md-light-surface-container), var(--md-dark-surface-container));
    --md-sys-color-surface-container-high: light-dark(var(--md-light-surface-container-high), var(--md-dark-surface-container-high));
    --md-sys-color-on-surface: light-dark(var(--md-light-on-surface), var(--md-dark-on-surface));
    --md-sys-color-on-surface-variant: light-dark(var(--md-light-on-surface-variant), var(--md-dark-on-surface-variant));
    --md-sys-color-primary: light-dark(var(--md-light-primary), var(--md-dark-primary));
    --md-sys-color-on-primary: light-dark(var(--md-light-on-primary), var(--md-dark-on-primary));
    --md-sys-color-primary-container: light-dark(var(--md-light-primary-container), var(--md-dark-primary-container));
    --md-sys-color-on-primary-container: light-dark(var(--md-light-on-primary-container), var(--md-dark-on-primary-container));
    --md-sys-color-secondary-container: light-dark(var(--md-light-secondary-container), var(--md-dark-secondary-container));
    --md-sys-color-on-secondary-container: light-dark(var(--md-light-on-secondary-container), var(--md-dark-on-secondary-container));
    --md-sys-color-outline: light-dark(var(--md-light-outline), var(--md-dark-outline));
    --md-sys-color-outline-variant: light-dark(var(--md-light-outline-variant), var(--md-dark-outline-variant));
    --md-sys-color-error: light-dark(var(--md-light-error), var(--md-dark-error));
    --md-sys-color-success-container: light-dark(var(--md-light-success-container), var(--md-dark-success-container));
    --md-sys-color-on-success-container: light-dark(var(--md-light-on-success-container), var(--md-dark-on-success-container));
    --md-sys-color-code-bg: light-dark(var(--md-light-code-bg), var(--md-dark-code-bg));
    --md-sys-color-code-fg: light-dark(var(--md-light-code-fg), var(--md-dark-code-fg));
  }
}

*, *::before, *::after {
  box-sizing: border-box;
}

body {
  font-family: var(--md-sys-typescale-font-plain);
  background-color: var(--md-sys-color-surface);
  color: var(--md-sys-color-on-surface);
  line-height: 1.5;
  margin: 0;
  padding-block: 2.5rem;
  padding-inline: 1rem;
  min-block-size: 100vh;
}

.container {
  inline-size: 100%;
  max-inline-size: 44rem;
  margin-inline: auto;
  display: flex;
  flex-direction: column;
  gap: 1.5rem;
}

.md-card {
  background-color: var(--md-sys-color-surface-container-low);
  border: 1px solid var(--md-sys-color-outline-variant);
  border-radius: var(--md-sys-shape-corner-large);
  padding: 2rem;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08), 0 4px 12px rgba(0, 0, 0, 0.05);
}

.md-card-centered {
  text-align: center;
}

h1, h2 {
  margin-block-start: 0;
  color: var(--md-sys-color-on-surface);
  letter-spacing: -0.015em;
}

h1 {
  font-size: 1.875rem;
  font-weight: 600;
  line-height: 1.25;
  margin-block-end: 0.5rem;
}

h2 {
  font-size: 1.25rem;
  font-weight: 600;
  line-height: 1.35;
  margin-block-end: 1rem;
  padding-block-end: 0.625rem;
  border-block-end: 1px solid var(--md-sys-color-outline-variant);
}

.subtitle {
  margin-block: 0 1.5rem;
  color: var(--md-sys-color-on-surface-variant);
  font-size: 1rem;
}

p {
  color: var(--md-sys-color-on-surface-variant);
  margin-block: 0 1rem;
}

a {
  color: var(--md-sys-color-primary);
  text-decoration: underline;
  text-underline-offset: 0.2em;
  font-weight: 500;
}

a:hover {
  text-decoration-thickness: 2px;
}

:where(a, button, input, select):focus-visible {
  outline: 3px solid var(--md-sys-color-primary);
  outline-offset: 2px;
}

.md-field {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  margin-block-end: 1.25rem;
}

label {
  display: inline-block;
  font-weight: 500;
  font-size: 0.9375rem;
  color: var(--md-sys-color-on-surface);
}

.required-mark {
  color: var(--md-sys-color-error);
  font-weight: 700;
}

.field-hint {
  font-size: 0.875rem;
  color: var(--md-sys-color-on-surface-variant);
  margin: 0;
}

input[type="text"],
input[type="url"],
select {
  inline-size: 100%;
  min-block-size: 48px;
  padding-block: 0.75rem;
  padding-inline: 1rem;
  font: inherit;
  font-size: max(1rem, 1em);
  color: var(--md-sys-color-on-surface);
  background-color: var(--md-sys-color-surface);
  border: 1px solid var(--md-sys-color-outline);
  border-radius: var(--md-sys-shape-corner-small);
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

input[type="text"]::placeholder,
input[type="url"]::placeholder {
  color: var(--md-sys-color-on-surface-variant);
  opacity: 0.75;
}

input[type="text"]:user-invalid,
input[type="url"]:user-invalid,
select:user-invalid {
  border-color: var(--md-sys-color-error);
  box-shadow: 0 0 0 1px var(--md-sys-color-error);
}

.md-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-block-size: 48px;
  padding-block: 0.75rem;
  padding-inline: 1.5rem;
  border-radius: var(--md-sys-shape-corner-full);
  font: inherit;
  font-size: 0.9375rem;
  font-weight: 600;
  text-decoration: none;
  cursor: pointer;
  border: 1px solid transparent;
  transition: background-color 0.15s ease, box-shadow 0.15s ease, border-color 0.15s ease;
}

.md-btn-full {
  inline-size: 100%;
}

.md-btn-filled {
  background-color: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
}

.md-btn-filled:hover {
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.2);
  opacity: 0.94;
}

.md-btn-tonal {
  background-color: var(--md-sys-color-secondary-container);
  color: var(--md-sys-color-on-secondary-container);
}

.md-btn-tonal:hover {
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.14);
}

.md-btn-outlined {
  background-color: transparent;
  color: var(--md-sys-color-primary);
  border-color: var(--md-sys-color-outline);
}

.md-btn-outlined:hover {
  background-color: var(--md-sys-color-surface-container);
}

.btn-group {
  display: flex;
  flex-wrap: wrap;
  gap: 0.75rem;
  justify-content: center;
  margin-block-start: 1.5rem;
}

.status-banner {
  margin-block-start: 1.5rem;
  padding-block: 0.875rem;
  padding-inline: 1rem;
  border-radius: var(--md-sys-shape-corner-medium);
  background-color: var(--md-sys-color-success-container);
  color: var(--md-sys-color-on-success-container);
  font-weight: 500;
}

.code-block {
  background-color: var(--md-sys-color-code-bg);
  color: var(--md-sys-color-code-fg);
  border: 1px solid var(--md-sys-color-outline-variant);
  border-radius: var(--md-sys-shape-corner-medium);
  padding-block: 1rem;
  padding-inline: 1.25rem;
  font-family: var(--md-sys-typescale-font-mono);
  font-size: 0.9375rem;
  overflow-x: auto;
  text-align: start;
  margin-block: 1.25rem;
}

code {
  background-color: var(--md-sys-color-surface-container-high);
  color: var(--md-sys-color-on-surface);
  padding-block: 0.125rem;
  padding-inline: 0.375rem;
  border-radius: 6px;
  font-family: var(--md-sys-typescale-font-mono);
  font-size: 0.875em;
  overflow-wrap: anywhere;
}

.module-list {
  list-style: none;
  padding: 0;
  margin-block: 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 0.625rem;
}

.module-item {
  background-color: var(--md-sys-color-surface);
  border: 1px solid var(--md-sys-color-outline-variant);
  border-radius: var(--md-sys-shape-corner-medium);
}

.module-link {
  display: flex;
  align-items: center;
  min-block-size: 48px;
  padding-block: 0.75rem;
  padding-inline: 1rem;
  font-family: var(--md-sys-typescale-font-mono);
  font-size: 0.9375rem;
  color: var(--md-sys-color-on-surface);
  text-decoration: none;
  border-radius: var(--md-sys-shape-corner-medium);
}

.module-link:hover {
  background-color: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-primary);
  text-decoration: underline;
}

.empty-state {
  text-align: center;
  color: var(--md-sys-color-on-surface-variant);
  padding-block: 1.5rem;
}

.card-footer-nav {
  margin-block-start: 1.5rem;
  padding-block-start: 1rem;
  border-block-start: 1px solid var(--md-sys-color-outline-variant);
  text-align: center;
}

.help-list {
  padding-inline-start: 1.25rem;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  color: var(--md-sys-color-on-surface-variant);
}

@media (pointer: coarse) {
  input[type="text"],
  input[type="url"],
  select,
  .md-btn,
  .module-link {
    min-block-size: 52px;
  }
}

@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after {
    transition: none !important;
  }
}

@media (forced-colors: active) {
  .md-card,
  .module-item,
  .md-btn {
    border: 1px solid ButtonText;
  }
}

@media (max-width: 640px) {
  body {
    padding-block: 1.25rem;
    padding-inline: 0.75rem;
  }
  .md-card {
    padding: 1.375rem;
  }
  .btn-group {
    flex-direction: column;
  }
  .md-btn {
    inline-size: 100%;
  }
}
`

var indexTmpl = template.Must(template.New("index").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="color-scheme" content="light dark">
    <title>Go Modules | {{.Host}}</title>
    <style>` + styleCSS + `</style>
</head>
<body>
    <main class="container">
        <section class="md-card" aria-labelledby="index-heading">
            <header style="text-align: center;">
                <h1 id="index-heading">{{.Host}}</h1>
                <p class="subtitle">Available Go Modules</p>
            </header>
            <ul class="module-list" role="list">
                {{range .Paths}}
                <li class="module-item">
                    <a class="module-link" href="https://pkg.go.dev/{{$.Host}}/{{.}}">{{$.Host}}/{{.}}</a>
                </li>
                {{else}}
                <li class="empty-state">No modules found.</li>
                {{end}}
            </ul>
            <nav class="card-footer-nav" aria-label="Administration">
                <a class="md-btn md-btn-outlined" href="/_admin">Manage Modules</a>
            </nav>
        </section>
    </main>
</body>
</html>
`))

var registerRepoTmpl = template.Must(template.New("registerRepo").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="color-scheme" content="light dark">
    <title>Register Go Module | {{.Host}}</title>
    <style>` + styleCSS + `</style>
</head>
<body>
    <main class="container">
        <section class="md-card" aria-labelledby="admin-heading">
            <header>
                <h1 id="admin-heading">Register a Go Module</h1>
                <p class="subtitle">Register or update a Go vanity import mapping on <code>{{.Host}}</code>.</p>
            </header>

            <form method="POST" action="/_admin">
                <div class="md-field">
                    <label for="path">Path <span class="required-mark" aria-hidden="true">*</span></label>
                    <p id="path-help" class="field-hint">Served at <code>{{.Host}}/&lt;path&gt;</code>.</p>
                    <input type="text" id="path" name="path" placeholder="my-repo" value="{{.Path}}" aria-describedby="path-help" autocorrect="off" autocapitalize="none" spellcheck="false" enterkeyhint="next" required>
                </div>

                <div class="md-field">
                    <label for="repo">Repository / Module Proxy URL <span class="required-mark" aria-hidden="true">*</span></label>
                    <p id="repo-help" class="field-hint">HTTPS Git repository URL or Go module proxy URL (e.g. Artifact Registry <code>*-go.pkg.dev</code>).</p>
                    <input type="url" id="repo" name="repo" placeholder="https://github.com/user/repo" value="{{.Repo}}" aria-describedby="repo-help" inputmode="url" autocorrect="off" autocapitalize="none" spellcheck="false" enterkeyhint="next" required>
                </div>

                <div class="md-field">
                    <label for="vcs">Version Control System</label>
                    <select name="vcs" id="vcs">
                        <option value="git" {{if eq .VCS "git"}}selected{{end}}>Git</option>
                        <option value="hg" {{if eq .VCS "hg"}}selected{{end}}>Mercurial</option>
                        <option value="svn" {{if eq .VCS "svn"}}selected{{end}}>Subversion</option>
                        <option value="bzr" {{if eq .VCS "bzr"}}selected{{end}}>Bazaar</option>
                        <option value="fossil" {{if eq .VCS "fossil"}}selected{{end}}>Fossil</option>
                        <option value="mod" {{if eq .VCS "mod"}}selected{{end}}>Go Module Proxy Protocol (Go 1.25+)</option>
                    </select>
                </div>

                <div class="md-field">
                    <label for="display">Source / Display URL (Optional)</label>
                    <p id="display-help" class="field-hint">Paste a registered source repo URL (auto-expanded) or three space-separated <code>go-source</code> templates.</p>
                    <input type="text" id="display" name="display" placeholder="home dir-template file-template" value="{{.Display}}" aria-describedby="display-help" autocorrect="off" autocapitalize="none" spellcheck="false" enterkeyhint="next">
                </div>

                <div class="md-field">
                    <label for="subdir">Subdirectory (VCS Only, Optional)</label>
                    <p id="subdir-help" class="field-hint">Explicit path within a VCS repository if <code>go.mod</code> is not at root (not used with <code>mod</code>).</p>
                    <input type="text" id="subdir" name="subdir" placeholder="submod" value="{{.Subdir}}" aria-describedby="subdir-help" autocorrect="off" autocapitalize="none" spellcheck="false" enterkeyhint="done">
                </div>

                <button type="submit" class="md-btn md-btn-filled md-btn-full">Register / Update Module</button>
            </form>

            {{if .Message}}
            <div class="status-banner" role="status">
                {{.Message}}
            </div>
            {{end}}

            <nav class="card-footer-nav" aria-label="Secondary">
                <a href="/">Back to Module List</a>
            </nav>
        </section>

        <section class="md-card" aria-labelledby="help-structure-heading">
            <h2 id="help-structure-heading">Help: Source Code vs. Go Module</h2>
            <ol class="help-list">
                <li><strong>Simple module:</strong> Repo path matches module path (1:1 mapping).</li>
                <li><strong>Submodule:</strong> If <code>/submod</code> has its own <code>go.mod</code>, register <code>path="repo/submod"</code> and explicit <code>subdir="submod"</code>.</li>
                <li><strong>Subpackage:</strong> If <code>/subpkg</code> is only a package inside the root module, register the root module only (<code>path="repo"</code>).</li>
            </ol>
        </section>

        <section class="md-card" aria-labelledby="help-display-heading">
            <h2 id="help-display-heading">Help: go-source Display String</h2>
            <p>Determines how <code>pkg.go.dev</code> links to source files using three templates: <code>&lt;home&gt; &lt;directory&gt; &lt;file&gt;</code>.</p>
            <ul class="help-list">
                <li><strong>GitHub:</strong> <code>https://github.com/&lt;user&gt;/&lt;repo&gt; https://github.com/&lt;user&gt;/&lt;repo&gt;/tree/main{/dir} https://github.com/&lt;user&gt;/&lt;repo&gt;/blob/main{/dir}/{file}#L{line}</code></li>
                <li><strong>GitLab:</strong> <code>https://gitlab.com/&lt;user&gt;/&lt;repo&gt; https://gitlab.com/&lt;user&gt;/&lt;repo&gt;/-/tree/main{/dir} https://gitlab.com/&lt;user&gt;/&lt;repo&gt;/-/blob/main{/dir}/{file}#L{line}</code></li>
                <li><strong>Bitbucket:</strong> <code>https://bitbucket.org/&lt;user&gt;/&lt;repo&gt; https://bitbucket.org/&lt;user&gt;/&lt;repo&gt;/src/main{/dir} https://bitbucket.org/&lt;user&gt;/&lt;repo&gt;/src/main{/dir}/{file}#lines-{line}</code></li>
                <li><strong>Cloud Source Repositories:</strong> <code>https://source.cloud.google.com/&lt;project&gt;/&lt;repo&gt; https://source.cloud.google.com/&lt;project&gt;/&lt;repo&gt;/+/main:{dir} https://source.cloud.google.com/&lt;project&gt;/&lt;repo&gt;/+/main:{dir}/{file}#L{line}</code></li>
            </ul>
        </section>
    </main>
</body>
</html>
`))

var vanityPageTmpl = template.Must(template.New("vanity").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="color-scheme" content="light dark">
    <title>{{.Import}} - Go Module</title>
    <style>` + styleCSS + `</style>
</head>
<body>
    <main class="container">
        <section class="md-card md-card-centered" aria-labelledby="module-heading">
            <header>
                <h1 id="module-heading">{{.Import}}</h1>
                <p class="subtitle">Go vanity import path for <code>{{.Import}}</code>.</p>
            </header>

            <pre class="code-block">$ go get {{.Import}}</pre>

            <div class="btn-group">
                <a href="https://pkg.go.dev/{{.Import}}{{if .Subpath}}/{{.Subpath}}{{end}}" class="md-btn md-btn-filled">Documentation</a>
                <a href="{{.Repo}}" class="md-btn md-btn-tonal">Source Code</a>
            </div>

            <nav class="card-footer-nav" aria-label="Secondary">
                <a href="/">View all modules on this server</a>
            </nav>
        </section>
    </main>
</body>
</html>`))
