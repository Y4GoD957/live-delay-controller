package desktop

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

	mbYesNo       = 0x4
	mbIconError   = 0x10
	mbIconWarning = 0x30
	mbDefButton2  = 0x100
	mbTopmost     = 0x40000
	idYes         = 6
)

var (
	user32      = windows.NewLazySystemDLL("user32.dll")
	messageBeep = user32.NewProc("MessageBeep")
)

// Instance claims a name for this process. The second result is false when
// another process already holds it. release gives the claim up.
func Instance(name string) (release func(), first bool, err error) {
	sum := sha256.Sum256([]byte(strings.ToLower(name)))
	handle, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(fmt.Sprintf(`Local\LiveDelayController-%x`, sum[:8])))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		_ = windows.CloseHandle(handle)
		return func() {}, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("single instance check: %w", err)
	}
	return func() { _ = windows.CloseHandle(handle) }, true, nil
}

func messageBox(title, text string, flags uint32) int32 {
	result, _ := windows.MessageBox(0, windows.StringToUTF16Ptr(text), windows.StringToUTF16Ptr(title), flags)
	return result
}

// Confirm asks a yes or no question, with no as the default answer.
func Confirm(title, text string) bool {
	return messageBox(title, text, mbYesNo|mbIconWarning|mbDefButton2|mbTopmost) == idYes
}

// Alert shows an error that has no other place to appear.
func Alert(title, text string) {
	messageBox(title, text, mbIconError|mbTopmost)
}

// Beep plays the default system sound.
func Beep() {
	messageBeep.Call(0)
}

// Marker holds a named mutex for as long as the process runs, so the installer
// can tell that the application is open.
func Marker(name string) (release func(), err error) {
	handle, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(name))
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, fmt.Errorf("create marker: %w", err)
	}
	return func() { _ = windows.CloseHandle(handle) }, nil
}

func unquote(command string) string { return strings.ReplaceAll(command, `"`, "") }

// Autostart starts the application when the user signs in.
type Autostart struct {
	Name string   // registry value name
	Args []string // arguments to start with
	key  string   // registry path under HKCU; tests use a throwaway one
}

func (a Autostart) path() string {
	if a.key != "" {
		return a.key
	}
	return runKey
}

func (a Autostart) command() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	parts := []string{syscall.EscapeArg(exe)}
	for _, arg := range a.Args {
		parts = append(parts, syscall.EscapeArg(arg))
	}
	return strings.Join(parts, " "), nil
}

// Enabled reports whether this executable is registered to start.
func (a Autostart) Enabled() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, a.path(), registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil // a profile with no startup entry yet
	}
	if err != nil {
		return false, fmt.Errorf("read startup entries: %w", err)
	}
	defer key.Close()

	value, _, err := key.GetStringValue(a.Name)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read startup entry: %w", err)
	}
	command, err := a.command()
	// the installer writes the same command, possibly with other quoting
	return strings.EqualFold(unquote(value), unquote(command)), err
}

// Set adds or removes the startup entry of the current user.
func (a Autostart) Set(enabled bool) error {
	if !enabled {
		return a.remove()
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, a.path(), registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open startup entries: %w", err)
	}
	defer key.Close()

	command, err := a.command()
	if err != nil {
		return err
	}
	if err := key.SetStringValue(a.Name, command); err != nil {
		return fmt.Errorf("add startup entry: %w", err)
	}
	return nil
}

// remove deletes the entry without creating anything that was not there.
func (a Autostart) remove() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, a.path(), registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open startup entries: %w", err)
	}
	defer key.Close()
	if err := key.DeleteValue(a.Name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("remove startup entry: %w", err)
	}
	return nil
}

func utf16Copy(dst []uint16, s string) {
	src := windows.StringToUTF16(strings.ReplaceAll(s, "\x00", ""))
	n := copy(dst, src)
	if n == len(dst) {
		dst[n-1] = 0
	}
}

func pointer[T any](v *T) uintptr { return uintptr(unsafe.Pointer(v)) }
