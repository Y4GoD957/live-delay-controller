package sysstats

import "testing"

func TestUsage(t *testing.T) {
	cpu, mem, err := Usage()
	if err != nil {
		t.Fatal(err)
	}
	if mem.WorkingSet < 1<<20 || mem.WorkingSet > 1<<34 || mem.PeakWorkingSet < mem.WorkingSet ||
		mem.Private < 1<<20 || cpu < 0 {
		t.Errorf("implausible values: cpu=%v memory=%+v", cpu, mem)
	}
}
