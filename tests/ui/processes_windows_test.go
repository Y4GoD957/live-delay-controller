package ui

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// describeChildren names the processes that report pid as their parent: what is
// left, how long ago each started and whether it still has a window. A process
// older than the engine only shares a reused number.
func describeChildren(pid int) string {
	names := map[int]string{}
	if snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0); err == nil {
		defer windows.CloseHandle(snapshot)
		var entry windows.ProcessEntry32
		entry.Size = uint32(unsafe.Sizeof(entry))
		for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
			names[int(entry.ProcessID)] = windows.UTF16ToString(entry.ExeFile[:])
		}
	}
	var found []string
	for _, child := range children(pid) {
		age := "unknown"
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(child)); err == nil {
			var created, exited, kernel, user windows.Filetime
			if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) == nil {
				age = time.Since(time.Unix(0, created.Nanoseconds())).Round(time.Second).String()
			}
			windows.CloseHandle(h)
		}
		found = append(found, fmt.Sprintf("%s pid=%d age=%s window=%v", names[child], child, age, windowOf(child, "") != 0))
	}
	return "[" + strings.Join(found, "; ") + "]"
}

// removeAllWhenReleased removes dir, waiting for the browser processes of the
// window, which hold its files for a moment after the application ends.
func removeAllWhenReleased(dir string) (err error) {
	for range 50 {
		if err = os.RemoveAll(dir); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

// suiteStarted bounds the age of anything a test can have started.
var suiteStarted = time.Now()

func startedSince(pid int, since time.Time) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false // a protected system process, or one that just ended
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return false
	}
	return time.Unix(0, created.Nanoseconds()).After(since)
}
