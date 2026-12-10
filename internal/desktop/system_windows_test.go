package desktop

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// testAutostart works on a throwaway key, removed at the end, so the real
// startup entries are never touched. The key does not exist yet, as in a profile
// that never had a startup program.
func testAutostart(t *testing.T) Autostart {
	t.Helper()
	base := fmt.Sprintf(`Software\LiveDelayControllerTest-%d-%d`, os.Getpid(), time.Now().UnixNano())
	a := Autostart{Name: "LiveDelayController", Args: []string{"-minimized"}, key: base + `\Run`}
	t.Cleanup(func() {
		for _, path := range []string{a.key, base} {
			if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil && !errors.Is(err, registry.ErrNotExist) {
				t.Error(err)
			}
		}
	})
	return a
}

func expectEnabled(t *testing.T, a Autostart, want bool) {
	t.Helper()
	if got, err := a.Enabled(); err != nil || got != want {
		t.Fatalf("Enabled() = %v, %v; want %v", got, err, want)
	}
}

func set(t *testing.T, a Autostart, enabled bool) {
	t.Helper()
	if err := a.Set(enabled); err != nil {
		t.Fatalf("Set(%v): %v", enabled, err)
	}
}

func TestAutostartWithoutTheKey(t *testing.T) {
	a := testAutostart(t)
	expectEnabled(t, a, false)
	set(t, a, false) // nothing to remove
	if _, err := registry.OpenKey(registry.CURRENT_USER, a.key, registry.QUERY_VALUE); !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf("disabling created the key: %v", err)
	}
	for range 3 {
		set(t, a, true)
		set(t, a, true)
		expectEnabled(t, a, true)
		set(t, a, false)
		set(t, a, false)
		expectEnabled(t, a, false)
	}
}

func TestAutostartLeavesOtherEntriesAlone(t *testing.T) {
	a := testAutostart(t)
	key, _, err := registry.CreateKey(registry.CURRENT_USER, a.key, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	if err := key.SetStringValue("OtherProgram", "other.exe"); err != nil {
		t.Fatal(err)
	}
	expectEnabled(t, a, false) // the key exists, our value does not

	// an entry left by a copy in another folder does not count as enabled
	if err := key.SetStringValue(a.Name, `"C:\somewhere else\LiveDelayController.exe" -minimized`); err != nil {
		t.Fatal(err)
	}
	expectEnabled(t, a, false)
	set(t, a, true)
	expectEnabled(t, a, true)
	set(t, a, false)
	if other, _, err := key.GetStringValue("OtherProgram"); err != nil || other != "other.exe" {
		t.Fatalf("another entry was changed: %q %v", other, err)
	}
}

func TestAutostartReportsMissingPermission(t *testing.T) {
	a := testAutostart(t)
	set(t, a, true)

	restrict := func(sddl string) {
		t.Helper()
		sd, err := windows.SecurityDescriptorFromString(sddl)
		if err != nil {
			t.Fatal(err)
		}
		dacl, _, err := sd.DACL()
		if err != nil {
			t.Fatal(err)
		}
		if err := windows.SetNamedSecurityInfo(`CURRENT_USER\`+a.key, windows.SE_REGISTRY_KEY,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
			t.Fatal(err)
		}
	}
	restrict("D:P(A;;KR;;;WD)") // read only for everyone
	defer restrict("D:P(A;;KA;;;WD)")

	expectEnabled(t, a, true) // reading still works
	for _, enabled := range []bool{true, false} {
		if err := a.Set(enabled); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			t.Errorf("Set(%v) = %v, want access denied", enabled, err)
		}
	}
}

func TestSecondInstanceIsDetected(t *testing.T) {
	release, first, err := Instance("desktop-test")
	if err != nil || !first {
		t.Fatalf("first = %v, %v", first, err)
	}
	if _, second, err := Instance("desktop-test"); err != nil || second {
		t.Fatalf("second claim succeeded: %v %v", second, err)
	}
	release()
	release2, again, err := Instance("desktop-test")
	if err != nil || !again {
		t.Fatalf("after release: %v %v", again, err)
	}
	release2()
}
