package sysstats

import "testing"

func TestUsage(t *testing.T) {
	cpu, mem, err := Usage()
	if err != nil {
		t.Fatal(err)
	}
	if mem < 1<<20 || mem > 1<<34 || cpu < 0 {
		t.Errorf("implausible values: cpu=%v memory=%d", cpu, mem)
	}
}
