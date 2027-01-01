// Package ui embeds the pages for trib serve and trib host.
package ui

import (
	"embed"
	"html/template"
	"io/fs"
)

//go:generate go run ./names web/names.js

//go:embed web host templates
var files embed.FS

// Each server sees only the files it serves, rooted at its own index.html.
var (
	Dashboard = subtree("web")
	Host      = subtree("host")
)

// These pages are rendered on the server, outside both static file trees.
var (
	FirstCheck = template.Must(template.ParseFS(files, "templates/first-check.html"))
	SignIn     = template.Must(template.ParseFS(files, "templates/sign-in.html"))
	Connect    = template.Must(template.ParseFS(files, "templates/connect.html"))
)

func subtree(dir string) fs.FS {
	f, err := fs.Sub(files, dir)
	if err != nil {
		panic(err) // the paths are fixed at build time
	}
	return f
}
