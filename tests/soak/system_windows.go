package main

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32       = windows.NewLazySystemDLL("kernel32.dll")
	getHandleCount = kernel32.NewProc("GetProcessHandleCount")
	getMemoryInfo  = kernel32.NewProc("K32GetProcessMemoryInfo")
	memoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	systemTimes    = kernel32.NewProc("GetSystemTimes")
	executionState = kernel32.NewProc("SetThreadExecutionState")
)

type memoryCounters struct {
	cb                         uint32
	pageFaults                 uint32
	peakWorkingSet, workingSet uintptr
	quotaPeakPaged, quotaPaged uintptr
	quotaPeakNonPaged          uintptr
	quotaNonPaged              uintptr
	pagefile, peakPagefile     uintptr
}

// processUsage returns the resources of a process.
func processUsage(pid int) (usage, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return usage{}, err
	}
	defer windows.CloseHandle(h)

	var u usage
	if r, _, e := getHandleCount.Call(uintptr(h), uintptr(unsafe.Pointer(&u.Handles))); r == 0 {
		return usage{}, e
	}
	m := memoryCounters{}
	m.cb = uint32(unsafe.Sizeof(m))
	if r, _, e := getMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.cb)); r == 0 {
		return usage{}, e
	}
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return usage{}, err
	}
	ticks := func(f windows.Filetime) time.Duration {
		return time.Duration(int64(f.HighDateTime)<<32|int64(f.LowDateTime)) * 100
	}
	u.WorkingSet, u.Private = uint64(m.workingSet), uint64(m.pagefile)
	u.CPU = ticks(kernel) + ticks(user)
	return u, nil
}

// systemMemory returns physical memory and how much more can still be
// committed before Windows runs out.
func systemMemory() (system, error) {
	status := struct {
		length                               uint32
		load                                 uint32
		totalPhys, availPhys                 uint64
		totalPageFile, availPageFile         uint64
		totalVirtual, availVirtual, extended uint64
	}{}
	status.length = uint32(unsafe.Sizeof(status))
	if r, _, e := memoryStatusEx.Call(uintptr(unsafe.Pointer(&status))); r == 0 {
		return system{}, e
	}
	return system{
		TotalMB:          mb(status.totalPhys),
		AvailableMB:      mb(status.availPhys),
		CommitLimitMB:    mb(status.totalPageFile),
		CommitHeadroomMB: mb(status.availPageFile),
	}, nil
}

func freeDiskMB(dir string) (float64, error) {
	var free uint64
	err := windows.GetDiskFreeSpaceEx(windows.StringToUTF16Ptr(dir), &free, nil, nil)
	return mb(free), err
}

// descendants returns pid and every process started by it. FFmpeg installed by
// some package managers is a small launcher that runs the real program as a
// child.
func descendants(pid int) []int {
	all := []int{pid}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return all
	}
	defer windows.CloseHandle(snapshot)
	children := map[int][]int{}
	entry := windows.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		parent := int(entry.ParentProcessID)
		children[parent] = append(children[parent], int(entry.ProcessID))
	}
	for i := 0; i < len(all) && len(all) < 64; i++ {
		all = append(all, children[all[i]]...)
	}
	return all
}

// killChildrenOnExit puts this process in a job that ends every child with it,
// even if it is terminated without a chance to clean up.
func killChildrenOnExit() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return err
	}
	// the handle is deliberately never closed: Windows closes it on exit
	return windows.AssignProcessToJobObject(job, windows.CurrentProcess())
}

// streamingPrograms lists programs that suggest a broadcast may be in progress.
func streamingPrograms() ([]string, error) {
	var found []string
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, windows.StringToUTF16Ptr("LiveDelayControllerRunning"))
	switch {
	case err == nil:
		_ = windows.CloseHandle(h)
		found = append(found, "Live Delay Controller")
	case !errors.Is(err, windows.ERROR_FILE_NOT_FOUND):
		return nil, fmt.Errorf("look for a running controller: %w", err)
	}

	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if name := windows.UTF16ToString(entry.ExeFile[:]); strings.EqualFold(name, "obs64.exe") {
			return append(found, "OBS Studio"), nil
		}
	}
	return found, nil
}

// processorTimes returns the busy and total time of all processors since boot.
func processorTimes() (busy, total time.Duration, err error) {
	var idle, kernel, user windows.Filetime
	if r, _, e := systemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); r == 0 {
		return 0, 0, e
	}
	ticks := func(f windows.Filetime) time.Duration {
		return time.Duration(int64(f.HighDateTime)<<32|int64(f.LowDateTime)) * 100
	}
	total = ticks(kernel) + ticks(user) // kernel time includes idle time
	return total - ticks(idle), total, nil
}

// keepAwake holds the system awake, as a media player does, until release or
// the end of the process. The display may still turn off.
func keepAwake() (release func(), err error) {
	const continuous, systemRequired = 0x80000000, 0x00000001
	done, failed := make(chan struct{}), make(chan error, 1)
	go func() {
		// the request belongs to the thread that made it
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if r, _, e := executionState.Call(continuous | systemRequired); r == 0 {
			failed <- e
			return
		}
		failed <- nil
		<-done
		executionState.Call(continuous)
	}()
	if err := <-failed; err != nil {
		return nil, err
	}
	return func() { close(done) }, nil
}
