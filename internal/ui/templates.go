// Package ui renders the human-facing HTML pages (module index, admin
// registration form, and browser landing page).
package ui

import (
	"embed"
	"html/template"
	"io"
)

//go:embed templates/*.html templates/style.css
var templateFS embed.FS

//go:embed templates/style.css
var styleCSS string

var templates = template.Must(
	template.New("ui").
		Funcs(template.FuncMap{
			"styleCSS": func() template.CSS {
				return template.CSS(styleCSS)
			},
		}).
		ParseFS(templateFS, "templates/*.html"),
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

// DefaultRenderer renders the built-in Material Design 3 HTML pages using
// embedded templates and responsive CSS.
type DefaultRenderer struct{}

// RenderIndex renders the built-in module directory index page to w.
func (DefaultRenderer) RenderIndex(w io.Writer, data IndexData) error {
	return templates.ExecuteTemplate(w, "index.html", data)
}

// RenderAdminForm renders the built-in administrative module registration form to w.
func (DefaultRenderer) RenderAdminForm(w io.Writer, data AdminFormData) error {
	return templates.ExecuteTemplate(w, "admin.html", data)
}

// RenderVanityPage renders the built-in human-facing HTML landing page for a Go module.
func (DefaultRenderer) RenderVanityPage(w io.Writer, data VanityPageData) error {
	return templates.ExecuteTemplate(w, "vanity.html", data)
}

var defaultRenderer DefaultRenderer

// RenderIndex renders the module directory index page to w.
func RenderIndex(w io.Writer, data IndexData) error {
	return defaultRenderer.RenderIndex(w, data)
}

// RenderAdminForm renders the administrative module registration form to w.
func RenderAdminForm(w io.Writer, data AdminFormData) error {
	return defaultRenderer.RenderAdminForm(w, data)
}

// RenderVanityPage renders the human-facing HTML landing page for a Go module.
func RenderVanityPage(w io.Writer, data VanityPageData) error {
	return defaultRenderer.RenderVanityPage(w, data)
}
