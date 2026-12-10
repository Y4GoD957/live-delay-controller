package main

import (
	"fmt"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// Notification groups, each with its own setting.
const (
	groupDelay       = "delay"       // delay and protection going on and off
	groupConnections = "connections" // OBS and destinations
	groupProblems    = "problems"
)

// notice is one thing to tell the user. key rate limits it.
type notice struct {
	group, key string
	title      string // key of trayText
	body       string // key of trayText, with one %s when arg is set
	arg        string
}

// watcher turns successive snapshots into notices.
type watcher struct {
	started bool
	prev    control.Snapshot
	onAir   string          // "live", "delayed" or "protected": the last settled state
	down    map[string]bool // destinations that were lost
}

func (w *watcher) update(s control.Snapshot) []notice {
	var out []notice
	add := func(group, key, title, body, arg string) {
		out = append(out, notice{group: group, key: key, title: title, body: body, arg: arg})
	}

	// only settled states count, so buffering and cuts stay quiet
	settled := ""
	switch {
	case s.Delay.Protection == "protected" || s.Delay.Protection == "degraded":
		settled = "protected"
	case s.Delay.Protection != "disabled":
	case s.Delay.State == "delayed":
		settled = "delayed"
	case s.Delay.State == "live":
		settled = "live"
	}
	if settled != "" && settled != w.onAir {
		seconds := fmt.Sprintf("%.0f", s.Delay.RequestedSeconds)
		switch {
		case !w.started || w.onAir == "" && settled == "live": // nothing happened
		case settled == "protected":
			add(groupDelay, "protected", "protectedTitle", "protectedBody", seconds)
		case settled == "delayed":
			add(groupDelay, "delayed", "delayTitle", "delayBody", seconds)
		default:
			add(groupDelay, "live", "liveTitle", "liveBody", "")
		}
		w.onAir = settled
	}

	failed := func(d control.DelayStatus) bool { return d.State == "error" || d.Protection == "error" }
	if failed(s.Delay) && !failed(w.prev.Delay) {
		add(groupProblems, "delay-error", "problem", "", s.Delay.Warning)
	}

	if w.started && w.prev.Publishing && !s.Publishing {
		add(groupConnections, "ingest", "obsTitle", "ingestLost", "")
	}
	if w.started && w.prev.OBSConnected && !s.OBSConnected {
		add(groupConnections, "websocket", "obsTitle", "websocketLost", "")
	}

	if w.down == nil || !s.OutputsRunning {
		w.down = map[string]bool{} // stopping on purpose is not a loss
	}
	before := map[string]string{}
	for _, l := range w.prev.Links {
		before[l.ID] = l.State
	}
	for _, l := range s.Links {
		if !s.OutputsRunning {
			break
		}
		switch {
		case l.State == "connected" && w.down[l.ID]:
			delete(w.down, l.ID)
			add(groupConnections, "up:"+l.ID, "destinationTitle", "destinationBack", l.Name)
		case l.State != "connected" && before[l.ID] == "connected":
			w.down[l.ID] = true
			add(groupConnections, "down:"+l.ID, "destinationTitle", "destinationLost", l.Name)
		}
	}

	w.started, w.prev = true, s
	return out
}
