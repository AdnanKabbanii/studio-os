//go:build !webdist

package webui

import "io/fs"

func Files() (fs.FS, bool) {
	return nil, false
}
