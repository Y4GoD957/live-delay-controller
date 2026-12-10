package sysstats

import (
	"runtime"
	"testing"
)

func TestReadRuntime(t *testing.T) {
	before := ReadRuntime()
	block := make([]byte, 8<<20)
	runtime.GC()
	after := ReadRuntime()
	runtime.KeepAlive(block)

	if after.HeapLiveBytes < 8<<20 {
		t.Errorf("live heap %d does not include the 8 MiB held", after.HeapLiveBytes)
	}
	if after.AllocatedBytes-before.AllocatedBytes < 8<<20 || after.GCCycles <= before.GCCycles {
		t.Errorf("counters did not advance: %+v then %+v", before, after)
	}
	if after.TotalBytes < after.HeapLiveBytes || after.GCPauseMaxMicros == 0 {
		t.Errorf("implausible: %+v", after)
	}
}
