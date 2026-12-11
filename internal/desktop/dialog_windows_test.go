package desktop

import (
	"testing"
	"unsafe"
)

// Windows refuses the dialog if the structure size is wrong.
func TestOpenFileNameLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("64-bit layout")
	}
	if size := unsafe.Sizeof(openFileName{}); size != 152 {
		t.Errorf("OPENFILENAMEW is %d bytes, want 152", size)
	}
	if pickFile(0, "anything else") != "" {
		t.Error("an unknown kind opened a dialog")
	}
}
