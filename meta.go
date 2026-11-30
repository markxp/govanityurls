package govanityurls

import (
	"html/template"
	"io"
)

// GoGetMeta holds the Go vanity import metadata rendered in response to "?go-get=1" requests.
type GoGetMeta struct {
	// Import is the vanity import path prefix (for example, "example.com/pkg").
	Import string

	// VCS is the version control system ("git", "hg", "svn", "bzr", "fossil", or "mod").
	VCS string

	// Repo is the HTTPS URL of the upstream repository root or module proxy.
	Repo string

	// Subdir is the optional Go 1.25+ repository subdirectory containing the module.
	Subdir string

	// Display is the space-separated home, directory, and file template string for "go-source".
	Display string
}

var goGetMetaTmpl = template.Must(template.New("go-get-meta").Parse(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="go-import" content="{{.Import}} {{.VCS}} {{.Repo}}{{if .Subdir}} {{.Subdir}}{{end}}">
<meta name="go-source" content="{{.Import}} {{.Display}}">
</head>
<body>
    <!-- Metadata only for go get -->
</body>
</html>`))

// RenderGoGetMeta writes the HTML document containing "go-import" and "go-source"
// meta tags required by the "go get" tool ("?go-get=1").
//
// The meta tags are placed directly inside <head> before any CSS or scripts so
// Go's restricted meta parser always discovers them reliably.
func RenderGoGetMeta(w io.Writer, data GoGetMeta) error {
	return goGetMetaTmpl.Execute(w, data)
}
