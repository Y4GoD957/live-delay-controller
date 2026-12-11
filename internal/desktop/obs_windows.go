package desktop

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// FindOBS returns the folder OBS Studio is installed in, or "". It only looks:
// nothing of OBS is read or changed. Portable and store copies are not found.
func FindOBS() string {
	var candidates []string
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\OBS Studio`, registry.QUERY_VALUE|view)
		if err != nil {
			continue
		}
		if dir, _, err := key.GetStringValue(""); err == nil {
			candidates = append(candidates, dir)
		}
		key.Close()
	}
	candidates = append(candidates, filepath.Join(os.Getenv("ProgramFiles"), "obs-studio"))
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "bin", "64bit", "obs64.exe")); err == nil {
			return dir
		}
	}
	return ""
}
