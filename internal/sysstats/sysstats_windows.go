// Package sysstats reports the resource use of this process.
package sysstats

import (
	"syscall"
	"time"
	"unsafe"
)

var procGetProcessMemoryInfo = syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// processMemoryCounters mirrors PROCESS_MEMORY_COUNTERS.
type processMemoryCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

// Usage returns the CPU time consumed so far and the current working set.
func Usage() (cpu time.Duration, workingSet uint64, err error) {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, 0, err
	}

	var creation, exit, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return 0, 0, err
	}
	// FILETIME durations are counted in 100 ns units
	ticks := func(f syscall.Filetime) time.Duration {
		return time.Duration(int64(f.HighDateTime)<<32|int64(f.LowDateTime)) * 100
	}

	var m processMemoryCounters
	m.cb = uint32(unsafe.Sizeof(m))
	if ok, _, callErr := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.cb)); ok == 0 {
		return 0, 0, callErr
	}

	return ticks(kernel) + ticks(user), uint64(m.workingSetSize), nil
}
