"use strict";

let eventsAt = 0;

async function renderEvents() {
  if (Date.now() - eventsAt < 3000) return;
  eventsAt = Date.now();
  const entries = (await request("GET", "logs")).filter((e) => e.level === "WARN" || e.level === "ERROR").slice(-4).reverse();
  $("events").replaceChildren(...(entries.length ? entries.map((e) =>
    element("li", {},
      element("span", { className: "muted", textContent: new Date(e.time).toLocaleTimeString(language) }),
      element("span", { textContent: eventTitle(e), title: e.message + " " + (e.details || "") }))) :
    [element("li", { className: "muted", textContent: t("overview.noEvents") })]));
}

// destinationBadge shows the connection state of one platform.
function destinationBadge(platform) {
  const node = element("span", { className: "badge" });
  const state = platform.enabled ? platform.state : "disabled";
  const [tone, iconName] = {
    connected: ["good", "circle-check"], connecting: ["warn", "loader-circle"], retrying: ["warn", "loader-circle"],
    failed: ["bad", "circle-x"], stopped: ["", "square"], disabled: ["", "circle"],
  }[state] || ["", "circle"];
  badge(node, tone, iconName, t("state." + state));
  return node;
}

let overviewShown = "";

PAGES.overview = {
  render({ ingest, metrics, platforms }) {
    const key = language + JSON.stringify(platforms.map((p) => [p.name, p.enabled, p.state, bitrate(p.bitrateBps)]));
    if (key !== overviewShown) {
      overviewShown = key;
      $("overview-platforms").replaceChildren(...(platforms.length ? platforms.map((p) =>
        element("li", {}, element("div", { className: "dest" },
          element("span", { className: "name", textContent: p.name }), destinationBadge(p),
          element("span", { className: "muted small", textContent: p.state === "connected" ? bitrate(p.bitrateBps) : "" })))) :
        [element("li", {}, element("div", { className: "stack tight" },
          element("span", { className: "muted", textContent: t("platform.none") }),
          button(t("platform.add"), "plus", () => showPage("platforms"))))]));
    }

    text("uptime", duration(ingest.uptimeSeconds));
    text("in", bitrate(metrics.ingestBps));
    text("out", bitrate(metrics.outgoingBps));
    text("cpu", (metrics.cpuPercent / metrics.logicalCpus).toFixed(1) + " %");
    text("memory", megabytes(metrics.memoryBytes));
    renderEvents().catch(() => {});
  },
};

PAGES.delay = {};

PAGES.performance = {
  render({ delay, buffer, metrics }) {
    text("p-cpu", (metrics.cpuPercent / metrics.logicalCpus).toFixed(1) + " %");
    text("p-memory", megabytes(metrics.memoryBytes));
    text("p-in", bitrate(metrics.ingestBps));
    text("p-out", bitrate(metrics.outgoingBps));
    text("buffer-bytes", megabytes(buffer.bytes) + " / " + megabytes(buffer.maxBytes));
    $("buffer-bar").style.width = Math.min(100, (buffer.seconds / delay.maxSeconds) * 100) + "%";
    text("repairs", metrics.timelineClamps + " / " + metrics.bufferResyncs);
  },
};
