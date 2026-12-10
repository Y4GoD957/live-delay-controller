package sysstats

import (
	"math"
	"runtime/metrics"
)

// Runtime is what the Go runtime reports about its own memory. Reading it does
// not stop the program.
type Runtime struct {
	HeapLiveBytes     uint64 `json:"heapLiveBytes"`     // objects, including not yet collected
	HeapRetainedBytes uint64 `json:"heapRetainedBytes"` // free or unused, not returned to the system
	HeapReleasedBytes uint64 `json:"heapReleasedBytes"` // returned to the system
	TotalBytes        uint64 `json:"totalBytes"`        // mapped by the runtime
	AllocatedBytes    uint64 `json:"allocatedBytes"`    // since start
	AllocatedObjects  uint64 `json:"allocatedObjects"`  // since start
	GCCycles          uint64 `json:"gcCycles"`
	GCPauseMaxMicros  uint64 `json:"gcPauseMaxMicros"` // longest pause since start, upper bucket bound
}

// ReadRuntime returns the current figures.
func ReadRuntime() Runtime {
	samples := []metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
		{Name: "/memory/classes/heap/unused:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
		{Name: "/memory/classes/total:bytes"},
		{Name: "/gc/heap/allocs:bytes"},
		{Name: "/gc/heap/allocs:objects"},
		{Name: "/gc/cycles/total:gc-cycles"},
		{Name: "/sched/pauses/total/gc:seconds"},
	}
	metrics.Read(samples)
	value := func(i int) uint64 {
		if samples[i].Value.Kind() != metrics.KindUint64 {
			return 0
		}
		return samples[i].Value.Uint64()
	}
	r := Runtime{
		HeapLiveBytes:     value(0),
		HeapRetainedBytes: value(1) + value(2),
		HeapReleasedBytes: value(3),
		TotalBytes:        value(4),
		AllocatedBytes:    value(5),
		AllocatedObjects:  value(6),
		GCCycles:          value(7),
	}
	if samples[8].Value.Kind() == metrics.KindFloat64Histogram {
		h := samples[8].Value.Float64Histogram()
		for i := len(h.Counts) - 1; i >= 0; i-- {
			if h.Counts[i] > 0 {
				bound := h.Buckets[i+1]
				if math.IsInf(bound, 1) {
					bound = h.Buckets[i]
				}
				// rounded up: it is a bound, and short pauses must not read as none
				r.GCPauseMaxMicros = uint64(math.Ceil(bound * 1e6))
				break
			}
		}
	}
	return r
}
