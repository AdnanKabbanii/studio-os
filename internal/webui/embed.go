//go:build webdist

package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

func Files() (fs.FS, bool) {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, false
	}
	return sub, true
}
