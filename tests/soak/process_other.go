//go:build !windows

package main

// processUsage is not implemented here; the figures stay zero.
func processUsage(int) (handles uint32, workingSet, private uint64, err error) {
	return 0, 0, 0, nil
}
