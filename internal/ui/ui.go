// Package ui embeds the pages for trib serve and trib host.
package ui

import (
	"embed"
	"io/fs"
)

//go:generate go run ./names web/names.js

//go:embed web host
var files embed.FS

// Each server sees only the files it serves, rooted at its own index.html.
var (
	Dashboard = subtree("web")
	Host      = subtree("host")
)

func subtree(dir string) fs.FS {
	f, err := fs.Sub(files, dir)
	if err != nil {
		panic(err) // the paths are fixed at build time
	}
	return f
}
