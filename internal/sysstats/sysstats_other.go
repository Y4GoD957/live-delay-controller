//go:build !windows

// Package sysstats reports the resource use of this process.
package sysstats

import (
	"errors"
	"time"
)

// Memory is the memory of this process.
type Memory struct {
	WorkingSet, PeakWorkingSet, Private uint64
}

// Usage is not implemented outside Windows yet.
func Usage() (time.Duration, Memory, error) {
	return 0, Memory{}, errors.New("process statistics are not implemented for this operating system")
}

// FreeMemory is unknown here.
func FreeMemory() uint64 { return 0 }

// FreeDisk is unknown here.
func FreeDisk(string) uint64 { return 0 }
