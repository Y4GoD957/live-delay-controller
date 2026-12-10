package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32       = windows.NewLazySystemDLL("kernel32.dll")
	getHandleCount = kernel32.NewProc("GetProcessHandleCount")
	getMemoryInfo  = kernel32.NewProc("K32GetProcessMemoryInfo")
)

type memoryCounters struct {
	cb                         uint32
	pageFaults                 uint32
	peakWorkingSet, workingSet uintptr
	quotaPeakPaged, quotaPaged uintptr
	quotaPeakNonPaged          uintptr
	quotaNonPaged              uintptr
	pagefile, peakPagefile     uintptr
	private                    uintptr
}

// processUsage returns the handle count and memory of a process.
func processUsage(pid int) (handles uint32, workingSet, private uint64, err error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, 0, 0, err
	}
	defer windows.CloseHandle(h)

	if r, _, e := getHandleCount.Call(uintptr(h), uintptr(unsafe.Pointer(&handles))); r == 0 {
		return 0, 0, 0, e
	}
	counters := memoryCounters{}
	counters.cb = uint32(unsafe.Sizeof(counters))
	if r, _, e := getMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&counters)), uintptr(counters.cb)); r == 0 {
		return 0, 0, 0, e
	}
	return handles, uint64(counters.workingSet), uint64(counters.private), nil
}
