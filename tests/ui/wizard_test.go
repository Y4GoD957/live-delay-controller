package ui

import (
	"testing"
	"time"
)

type broadcastStatus struct {
	OutputsRunning bool
	OutputsHeld    bool
	Ingest         struct{ Publishing bool }
}

func (a *instance) status() broadcastStatus {
	a.t.Helper()
	var s broadcastStatus
	if err := a.call("GET", "status", nil, &s); err != nil {
		a.t.Fatal(err)
	}
	return s
}

// Trying the connection during the setup assistant must never go on air, not
// even after it closes while OBS is still sending.
func TestSetupAssistantNeverStartsABroadcast(t *testing.T) {
	app := startApp(t, nil)
	destination := startSink(t)
	b := startBrowser(t)
	b.open(app.url())
	b.until("the assistant on a new installation", "document.querySelector('#wizard[open]')")
	app.addPlatform("Local test server", "rtmp://"+destination.address+"/live")

	stop := app.publish()
	waitUntil(t, 20*time.Second, "video from OBS", func() bool { return app.status().Ingest.Publishing })
	time.Sleep(3 * time.Second)
	if s := app.status(); s.OutputsRunning || destination.count() != 0 {
		t.Fatalf("sent while the assistant was open: %+v, %d sessions", s, destination.count())
	}

	b.click("#wizard [data-wizard=skip]")
	b.until("the warning that outputs are held", "!document.querySelector('#banner').hidden")
	time.Sleep(3 * time.Second)
	if s := app.status(); !s.OutputsHeld || s.OutputsRunning || destination.count() != 0 {
		t.Fatalf("closing the assistant started the broadcast: %+v, %d sessions", s, destination.count())
	}

	// once OBS stops, the next stream behaves as configured
	stop()
	// the engine waits 30 s of silence before treating the stream as ended
	waitUntil(t, 45*time.Second, "the hold to end", func() bool { return !app.status().OutputsHeld })
	app.publish()
	waitUntil(t, 30*time.Second, "the destination", func() bool { return destination.count() > 0 })

	b.open("about:blank") // only the fragment would not reload
	b.open(app.url())
	b.until("the interface", "document.querySelector('#nav [data-page]')")
	time.Sleep(2 * time.Second)
	if b.is("document.querySelector('#wizard[open]')") {
		t.Error("the assistant opened again")
	}
}
