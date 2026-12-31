//go:build !embedweb

package webassets

import "io/fs"

// DistFS returns nil when built without -tags embedweb (dev / API-only builds).
func DistFS() (fs.FS, error) {
	return nil, nil
}
