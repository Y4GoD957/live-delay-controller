//go:build !windows

package secrets

import "errors"

// System is not implemented outside Windows yet. Refusing is deliberate: stream
// keys must not fall back to plain files.
func System() (Store, error) {
	return nil, errors.New("no credential store is implemented for this operating system")
}
