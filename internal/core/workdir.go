package core

import (
	"os"
	"path/filepath"
)

// newWorkDir keeps large extraction/download trees out of /tmp, which is a
// small tmpfs on many Linux servers. It falls back to the system temp dir when
// the user cache is unavailable.
func newWorkDir(prefix string) (string, error) {
	base, err := os.UserCacheDir()
	if err == nil && base != "" {
		parent := filepath.Join(base, "Pack2Server", "tmp")
		if err := os.MkdirAll(parent, 0o755); err == nil {
			return os.MkdirTemp(parent, prefix)
		}
	}
	return os.MkdirTemp("", prefix)
}
