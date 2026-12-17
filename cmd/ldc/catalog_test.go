package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// The packaged control script and the plugins may only name commands the
// catalog offers.
func TestPackagedClientsNameKnownCommands(t *testing.T) {
	var c control.Controller
	s := &shortcuts{controller: &c}
	s.registerDesktopCommands()
	known := []string{}
	for _, info := range c.Commands() {
		known = append(known, info.ID)
	}
	quoted := regexp.MustCompile("[\"'`]((?:delay|protection|window)\\.[a-zA-Z]+)[\"'`]")
	// names of browser objects and files that look like commands
	other := []string{"delay.js", "window.js"}

	files := []string{"../../scripts/ldc-control.ps1"}
	for _, root := range []string{"../../plugins/streamdeck/src", "../../plugins/streamdeck/com.y4god957.livedelaycontroller.sdPlugin/ui", "../../plugins/streamerbot"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	found := 0
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range quoted.FindAllStringSubmatch(string(data), -1) {
			if id := m[1]; !slices.Contains(other, id) {
				found++
				if !slices.Contains(known, id) {
					t.Errorf("%s names %q, which the catalog does not offer", path, id)
				}
			}
		}
	}
	if found < 10 {
		t.Fatalf("only %d command names found: the files or the pattern changed", found)
	}
	// the window key of the Stream Deck builds the name from its setting
	for _, id := range []string{"window.show", "window.hide", "window.toggle"} {
		if !slices.Contains(known, id) {
			t.Errorf("%s is missing from the catalog", id)
		}
	}
}
