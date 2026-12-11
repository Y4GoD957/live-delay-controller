package ui

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestScreenshots photographs every page of a running application with a live
// stream, a working destination and a broken one. It only runs when
// LDC_UI_SHOTS names a directory; LDC_UI_BIN selects the executable.
func TestScreenshots(t *testing.T) {
	if os.Getenv("LDC_UI_SHOTS") == "" {
		t.Skip("LDC_UI_SHOTS is not set")
	}
	// a short protection delay, so its active state can be photographed
	app := startApp(t, map[string]any{"protectionDelaySeconds": 12})
	good := startSink(t)
	b := startBrowser(t)
	b.viewport(1180, 780, 1)
	b.open(app.url())
	b.until("the interface", "document.querySelector('#nav [data-page]')")
	time.Sleep(time.Second)
	// a wizard, if there is one, comes first
	if b.is("document.querySelector('#wizard[open]')") {
		b.screenshot("wizard")
		for _, step := range []string{"obs", "platforms", "delay", "hotkeys", "test", "done"} {
			b.click("#w-next")
			b.until("step "+step, "!document.querySelector('#wizard [data-step="+step+"]').hidden")
			time.Sleep(700 * time.Millisecond)
			b.screenshot("wizard-" + step)
		}
		b.click("#w-next")
		b.until("the wizard closed", "!document.querySelector('#wizard[open]')")
	}
	b.screenshot("overview-empty")

	app.addPlatform("Servidor de teste", "rtmp://"+good.address+"/live")
	app.addPlatform("Destino com falha", "rtmp://127.0.0.1:1/live")
	app.publish()
	waitUntil(t, 30*time.Second, "the destination", func() bool { return good.count() > 0 })
	if err := app.call("POST", "delay/set", map[string]int{"seconds": 10}, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(14 * time.Second)

	var pages []string
	b.eval("[...document.querySelectorAll('#nav [data-page]')].map(e => e.dataset.page)", &pages)
	for _, page := range pages {
		b.click("#nav [data-page=" + page + "]")
		time.Sleep(1500 * time.Millisecond)
		b.screenshot(page)
		if !b.is("document.querySelector('.page:not([hidden])').offsetHeight > 100") {
			t.Errorf("page %s shows nothing", page)
		}
		// only the page itself may scroll
		if !b.is("document.documentElement.scrollHeight <= innerHeight && document.documentElement.scrollWidth <= innerWidth") {
			t.Errorf("page %s overflows the window", page)
		}
	}

	b.click("#nav [data-page=platforms]")
	b.click("#add-platform")
	time.Sleep(500 * time.Millisecond)
	b.screenshot("add-platform")
	b.eval("document.querySelector('#platform-dialog').close()", nil)

	if b.is("document.querySelector('#compact')") {
		b.click("#compact")
		b.viewport(400, 560, 1)
		time.Sleep(time.Second)
		b.screenshot("compact")
		b.click("#c-expand")
		b.viewport(1180, 780, 1)
	}

	b.click("#nav [data-page=overview]")
	if err := app.call("POST", "protection/enable", map[string]int{"seconds": 45}, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	b.screenshot("overview-arming")
	// enforced, but one destination is not receiving
	waitUntil(t, 60*time.Second, "degraded protection", func() bool { return b.is(modeIs("degraded")) })
	b.screenshot("overview-degraded")
	if ids := app.platformIDs(); len(ids) == 2 {
		if err := app.call("DELETE", "platforms/"+ids[1], nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	waitUntil(t, 20*time.Second, "protection", func() bool { return b.is(modeIs("protected")) })
	b.screenshot("overview-protected")

	// a small window, as at a high display scale
	b.click("#nav [data-page=overview]")
	b.viewport(620, 420, 2)
	time.Sleep(time.Second)
	b.screenshot("overview-small")

	if len(b.errors) > 0 {
		t.Errorf("page errors: %s", strings.Join(b.errors, "\n"))
	}
}
