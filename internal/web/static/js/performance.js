"use strict";

// The performance page. History is kept in the window only, one sample a
// second, so it starts when the window opens.

const HISTORY = 120;
const SERIES = {
  "spark-in": { read: (s) => s.metrics.ingestBps, format: bitrate },
  "spark-out": { read: (s) => s.metrics.outgoingBps, format: bitrate },
  "spark-memory": { read: (s) => s.metrics.memoryBytes, format: megabytes },
};
const samples = Object.fromEntries(Object.keys(SERIES).map((id) => [id, []]));
let sampledAt = 0;

function sample(current) {
  if (Date.now() - sampledAt < 1000) return;
  sampledAt = Date.now();
  for (const [id, series] of Object.entries(SERIES)) {
    samples[id].push(series.read(current));
    if (samples[id].length > HISTORY) samples[id].shift();
  }
}

// drawSpark plots one series against its own scale, from zero.
function drawSpark(id) {
  const values = samples[id];
  const top = Math.max(...values, 1);
  const points = values.map((value, i) =>
    `${((HISTORY - values.length + i) / (HISTORY - 1)) * 100},${54 - (value / top) * 52}`);
  $(id).querySelector("polyline").setAttribute("points", points.join(" "));
  const format = SERIES[id].format;
  const peak = values.length ? Math.max(...values) : 0;
  const caption = $(id + "-note");
  if (!caption.dataset.hover) text(caption, fill("perf.peak", { value: format(peak) }));
}

for (const id of Object.keys(SERIES)) {
  const chart = $(id);
  const caption = $(id + "-note");
  chart.addEventListener("pointermove", (event) => {
    const box = chart.getBoundingClientRect();
    const slot = Math.round(((event.clientX - box.left) / box.width) * (HISTORY - 1));
    const index = slot - (HISTORY - samples[id].length);
    if (index < 0 || index >= samples[id].length) return;
    caption.dataset.hover = "1";
    text(caption, fill("perf.at", { value: SERIES[id].format(samples[id][index]), ago: samples[id].length - 1 - index }));
  });
  chart.addEventListener("pointerleave", () => delete caption.dataset.hover);
}

PAGES.performance = {
  render(current) {
    const { delay, buffer, metrics, ingest, platforms } = current;
    text("p-cpu", (metrics.cpuPercent / metrics.logicalCpus).toFixed(1) + " %");
    text("p-memory", megabytes(metrics.memoryBytes));
    text("p-heap", megabytes(metrics.runtime.heapLiveBytes));
    text("buffer-bytes", fill("count.of", { count: megabytes(buffer.bytes), total: megabytes(buffer.maxBytes) }));
    text("p-uptime", duration(metrics.uptimeSeconds));
    text("p-stream", duration(ingest.uptimeSeconds));
    text("p-clamps", String(metrics.timelineClamps));
    text("p-resyncs", String(metrics.bufferResyncs));
    text("p-in", bitrate(metrics.ingestBps));
    text("p-out", bitrate(metrics.outgoingBps));
    $("buffer-bar").style.width = Math.min(100, (buffer.seconds / delay.maxSeconds) * 100) + "%";
    text("buffer-seconds", fill("perf.ofMaximum", { count: seconds(buffer.seconds), total: seconds(delay.maxSeconds) }));
    Object.keys(SERIES).forEach(drawSpark);

    $("p-destinations").replaceChildren(...(platforms.length ? platforms.map((p) => element("tr", {},
      element("td", { textContent: p.name }),
      element("td", { textContent: t("state." + (p.enabled ? p.state : "disabled")) }),
      element("td", { textContent: p.state === "connected" ? bitrate(p.bitrateBps) : "–" }),
      element("td", { textContent: String(p.queued) }),
      element("td", { textContent: String(p.dropped) }),
      element("td", { textContent: String(Math.max(0, p.connections - 1)) }))) :
      [element("tr", {}, element("td", { colSpan: 6, className: "muted", textContent: t("platform.none") }))]));
  },
};
