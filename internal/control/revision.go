package control

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// ErrStale refuses a write made from values that are no longer the current ones,
// so that it cannot silently undo a newer change.
var ErrStale = errors.New("the settings changed since they were read: nothing was saved")

// Revision identifies a value that can be edited and written back. A write names
// the revision it was made from; the setters compare it with the current one
// under the same lock that saves.
func Revision(v any) string {
	data, _ := json.Marshal(v) // plain values: it cannot fail
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// stale reports whether base, when one is given, is not the revision of current.
func stale(base []string, current any) bool {
	return len(base) > 0 && base[0] != Revision(current)
}
