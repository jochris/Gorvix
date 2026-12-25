// Package webui embeds the built frontend (web/dist) into the backend
// binary so the panel ships as a single file on a single port.
//
// The dist folder in the repo only carries a placeholder index.html, so
// `go build` works without a frontend build. `make build` (repo root)
// and the release workflow copy the real web/dist over it before
// compiling; everything else under dist/ is gitignored.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embedded embed.FS

// FS returns the embedded frontend files rooted at dist/.
func FS() fs.FS {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		// The embed directive guarantees dist exists.
		panic(err)
	}
	return sub
}
