// Package web holds the built web UI, so that the server ships as one binary.
package web

import (
	"embed"
	"io/fs"
)

// dist is produced by `pnpm build`. A fresh checkout has only a placeholder
// in it, and the server then runs without a web UI.
//
//go:embed all:dist
var dist embed.FS

// Dist returns the build output, rooted at the site root.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
