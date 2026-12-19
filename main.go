// VibeTube: a small YouTube-style test app. A Go backend (stdlib only, in
// internal/server) serves a Svelte single-page app that is embedded into the binary
// at build time.
package main

import (
	"embed"
	"io/fs"
	"log"

	"vibetube/internal/server"
)

//go:embed all:web/dist
var webDist embed.FS

func main() {
	dist, err := fs.Sub(webDist, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	server.Run(dist)
}
