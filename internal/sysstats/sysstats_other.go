//go:build !windows

// Package sysstats reports the resource use of this process.
package sysstats

import (
	"errors"
	"time"
)

// Usage is not implemented outside Windows yet.
func Usage() (time.Duration, uint64, error) {
	return 0, 0, errors.New("process statistics are not implemented for this operating system")
}
