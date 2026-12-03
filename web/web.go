// Package web embeds the built UI from web/dist. A Go build without a UI build
// still compiles, since web/dist always holds .keep; such a binary serves a
// one-line page saying the UI was not built.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built UI's files, rooted at web/dist.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is a valid path, and embedded
	}
	return sub
}

// Built reports whether the UI was built into this binary: whether
// web/dist held index.html at build time.
func Built() bool {
	_, err := fs.Stat(Dist(), "index.html")
	return err == nil
}

// NotBuiltPage is what a binary built without the UI serves in its place.
const NotBuiltPage = "<!doctype html><title>Baton</title><p>The web UI was not built into this binary: run npm ci and npm run build in web/, then build baton again.</p>\n"
