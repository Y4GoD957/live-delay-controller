//go:build !windows

package private

import "os"

// File gives only the owner access to path.
func File(path string) error { return os.Chmod(path, 0o600) }
