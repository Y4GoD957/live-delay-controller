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

// Memory is the memory of this process as Windows accounts it.
type Memory struct {
	WorkingSet     uint64 // resident
	PeakWorkingSet uint64
	Private        uint64 // committed to this process alone
}

// Usage returns the CPU time consumed so far and the memory in use.
func Usage() (cpu time.Duration, memory Memory, err error) {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, Memory{}, err
	}

	var creation, exit, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return 0, Memory{}, err
	}
	// FILETIME durations are counted in 100 ns units
	ticks := func(f syscall.Filetime) time.Duration {
		return time.Duration(int64(f.HighDateTime)<<32|int64(f.LowDateTime)) * 100
	}

	var m processMemoryCounters
	m.cb = uint32(unsafe.Sizeof(m))
	if ok, _, callErr := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.cb)); ok == 0 {
		return 0, Memory{}, callErr
	}

	return ticks(kernel) + ticks(user), Memory{
		WorkingSet:     uint64(m.workingSetSize),
		PeakWorkingSet: uint64(m.peakWorkingSetSize),
		Private:        uint64(m.pagefileUsage),
	}, nil
}
