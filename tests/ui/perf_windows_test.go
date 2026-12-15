package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getProcessMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

type usage struct {
	cpu       time.Duration // processor time used since it started
	private   uint64        // private bytes
	processes int
}

// tree sums a process and everything it started.
func tree(t *testing.T, root int) usage {
	t.Helper()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snapshot)
	children := map[uint32][]uint32{}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
	}
	var total usage
	var visit func(pid uint32)
	visit = func(pid uint32) {
		handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			return // it ended meanwhile
		}
		defer windows.CloseHandle(handle)
		var created, exited, kernel, user windows.Filetime
		if windows.GetProcessTimes(handle, &created, &exited, &kernel, &user) != nil {
			return
		}
		ticks := func(f windows.Filetime) time.Duration {
			return time.Duration(uint64(f.HighDateTime)<<32|uint64(f.LowDateTime)) * 100
		}
		counters := struct {
			Size                                                     uint32
			PageFaults                                               uint32
			PeakWorkingSet, WorkingSet, QuotaPeakPaged, QuotaPaged   uintptr
			QuotaPeakNonPaged, QuotaNonPaged, Pagefile, PeakPagefile uintptr
			Private                                                  uintptr
		}{}
		counters.Size = uint32(unsafe.Sizeof(counters))
		getProcessMemoryInfo.Call(uintptr(handle), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size))
		total.cpu += ticks(kernel) + ticks(user)
		total.private += uint64(counters.Private)
		total.processes++
		for _, child := range children[pid] {
			if child != pid {
				visit(child)
			}
		}
	}
	visit(uint32(root))
	return total
}

// rendering reads the counters the browser keeps about the page, or nil.
func rendering(b *browser) map[string]float64 {
	if b == nil {
		return nil
	}
	var reply struct {
		Metrics []struct {
			Name  string
			Value float64
		}
	}
	if json.Unmarshal(b.call("Performance.getMetrics", map[string]any{}), &reply) != nil {
		return nil
	}
	values := map[string]float64{}
	for _, m := range reply.Metrics {
		values[m.Name] = m.Value
	}
	return values
}

// TestInterfaceCost measures the application in LDC_UI_BIN (or this checkout)
// and prints the figures. It only runs when LDC_UI_PERF is set.
func TestInterfaceCost(t *testing.T) {
	if os.Getenv("LDC_UI_PERF") == "" {
		t.Skip("LDC_UI_PERF is not set")
	}
	bin := executable(t)
	dir := scratchDir(t)
	a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: dir}
	cfg := map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api}
	mode := os.Getenv("LDC_UI_PERF")
	if !strings.HasPrefix(mode, "alpha1") {
		cfg["interface"] = map[string]any{"setupDone": true, "notifications": false}
	}
	writeConfig(t, dir, cfg)
	engine := startProcess(t, nil, bin, "-config", filepath.Join(dir, "config.json"), "-no-window", "-no-hotkeys")
	a.waitReady()
	t.Cleanup(func() {
		for _, id := range a.platformIDs() {
			_ = a.call("DELETE", "platforms/"+id, nil, nil)
		}
	})

	var window *process
	var page *browser // set while the window is open
	duration := 30 * time.Second
	measure := func(phase string) {
		time.Sleep(10 * time.Second) // let it settle
		sum := func() (engineUse, windowUse usage) {
			engineUse = tree(t, engine.cmd.Process.Pid)
			if window != nil && window.running() {
				windowUse = tree(t, window.cmd.Process.Pid)
			}
			return
		}
		e0, w0 := sum()
		r0 := rendering(page)
		start := time.Now()
		time.Sleep(duration)
		e1, w1 := sum()
		elapsed := time.Since(start).Seconds()
		percent := func(before, after usage) float64 { return (after.cpu - before.cpu).Seconds() / elapsed * 100 }
		t.Logf("RESULT %-28s engine %5.2f%% %4d MB | window %5.2f%% %4d MB in %d processes", phase,
			percent(e0, e1), e1.private>>20, percent(w0, w1), w1.private>>20, w1.processes)
		if r1 := rendering(page); r0 != nil && r1 != nil {
			per := func(name string) float64 { return (r1[name] - r0[name]) / elapsed }
			t.Logf("RENDER %-28s %5.1f layouts/s %5.1f style recalcs/s script %5.1f ms/s task %5.1f ms/s", phase,
				per("LayoutCount"), per("RecalcStyleCount"), per("ScriptDuration")*1000, per("TaskDuration")*1000)
		}
	}

	// only the engine while broadcasting, over a longer time
	if strings.HasSuffix(mode, "-engine") {
		duration = time.Minute
		destination := startSink(t)
		a.addPlatform("Local test server", "rtmp://"+destination.address+"/live")
		a.publish()
		waitUntil(t, 30*time.Second, "the broadcast", func() bool { return destination.count() > 0 })
		measure("broadcasting, tray only")
		return
	}

	measure("idle, no window")
	p, b, handle := a.openWindow(bin)
	window, page = p, b
	b.call("Performance.enable", map[string]any{})
	measure("idle, window open")

	destination := startSink(t)
	a.addPlatform("Local test server", "rtmp://"+destination.address+"/live")
	a.publish()
	waitUntil(t, 30*time.Second, "the broadcast", func() bool { return destination.count() > 0 })
	measure("broadcasting, dashboard")
	showWindowProc.Call(uintptr(handle), swMinimize)
	measure("broadcasting, minimized")
	page = nil
	postMessageW.Call(uintptr(handle), wmClose, 0, 0)
	waitUntil(t, 15*time.Second, "the window to close", func() bool { return !window.running() })
	measure("broadcasting, tray only")

	// the same minute with the delay going up and down every few seconds
	done := make(chan struct{})
	changed := make(chan struct{})
	go func() {
		defer close(changed)
		for i := 0; ; i++ {
			var err error
			if i%2 == 0 {
				err = a.call("POST", "delay/set", map[string]any{"seconds": 10}, nil)
			} else {
				err = a.call("POST", "delay/disable", map[string]any{}, nil)
			}
			if err != nil {
				t.Error(err)
			}
			select {
			case <-done:
				return
			case <-time.After(6 * time.Second):
			}
		}
	}()
	duration = time.Minute
	measure("delay changing, tray only")
	close(done)
	<-changed
}
