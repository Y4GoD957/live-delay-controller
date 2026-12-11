"use strict";

function modeOf(delay, publishing) {
  if (delay.protection !== "disabled") {
    return { arming: "arming", protected: "protected", transitioning: "transition", degraded: "degraded", error: "error" }[delay.protection];
  }
  if (delay.state === "error") return "error";
  if (!publishing && !delay.covering && delay.state !== "delayed") return "offline";
  return { live: "normal", idle: "offline", delayed: "delayed", buffering: "buffering", transition: "transition" }[delay.state];
}

function renderPresets(delay) {
  if (!settings) return;
  for (const box of document.querySelectorAll("[data-presets]")) {
    const values = [0, ...settings.presets];
    if (box.dataset.values !== values.join()) {
      box.dataset.values = values.join();
      box.replaceChildren(...values.map((value) => {
        const preset = element("button", { textContent: value + " s", onclick: () => act("POST", "delay/set", { seconds: value }) });
        preset.dataset.seconds = value;
        return preset;
      }));
    }
    for (const preset of box.children) {
      const value = Number(preset.dataset.seconds);
      preset.disabled = value > delay.maxSeconds;
      preset.classList.toggle("selected", value === delay.requestedSeconds);
    }
  }
}

let eventsAt = 0;

async function renderEvents() {
  if (Date.now() - eventsAt < 3000) return;
  eventsAt = Date.now();
  const entries = (await request("GET", "logs")).filter((e) => e.level !== "INFO" && e.level !== "DEBUG").slice(-5).reverse();
  $("events").replaceChildren(...(entries.length ? entries.map((e) =>
    element("li", { textContent: `${new Date(e.time).toLocaleTimeString(language)} ${e.message} ${e.details || ""}` })) :
    [element("li", { textContent: "–" })]));
}

PAGES.overview = {
  render({ delay, buffer, ingest, metrics, platforms, outputsRunning }) {
    const mode = modeOf(delay, ingest.publishing);
    text("mode", t("mode." + mode));
    $("mode").dataset.state = mode;
    text("applied", delay.covering ? "—" : seconds(delay.appliedSeconds));
    text("requested", seconds(delay.requestedSeconds));
    text("buffered", seconds(buffer.seconds));
    text("remaining", delay.remainingSeconds > 0 ? seconds(delay.remainingSeconds) : "–");
    const onAir = delay.covering ? "screen" : ingest.publishing || delay.state === "delayed" ? "game" : "nothing";
    text("on-air", t("air." + onAir));
    const exposed = delay.exposed && onAir === "game";
    text("exposed", t(exposed ? "yes" : "no"));
    $("exposed").className = exposed ? "tone-warn" : "tone-good";
    text("receiving", outputsRunning ? t(delay.receiving ? "all" : "notAll") : "–");
    $("progress").hidden = !(delay.progress < 1 && delay.requestedSeconds > 0);
    $("progress-bar").style.width = delay.progress * 100 + "%";
    $("unprotect").disabled = delay.protection === "disabled";

    text("uptime", duration(ingest.uptimeSeconds));
    text("in", bitrate(metrics.ingestBps));
    text("out", bitrate(metrics.outgoingBps));
    text("cpu", (metrics.cpuPercent / metrics.logicalCpus).toFixed(1) + " %");
    text("memory", megabytes(metrics.memoryBytes));
    text("active", platforms.filter((p) => p.state === "connected").length + " / " + platforms.filter((p) => p.enabled).length);

    $("overview-platforms").replaceChildren(...(platforms.length ? platforms.map((p) =>
      element("li", {},
        element("span", { textContent: p.name }),
        element("span", { textContent: p.enabled ? t("state." + p.state) : t("platform.disabled") }))) :
      [element("li", { textContent: t("platform.none") })]));
    renderPresets(delay);
    renderEvents().catch(() => {});
  },
};

PAGES.delay = {
  render({ delay }) {
    renderPresets(delay);
    $("custom").max = delay.maxSeconds;
  },
};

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

for (const control of document.querySelectorAll("[data-post]")) control.onclick = () => act("POST", control.dataset.post);

$("custom-form").addEventListener("submit", (event) => {
  event.preventDefault();
  act("POST", "delay/set", { seconds: Number($("custom").value) });
});
$("custom-protect").onclick = () => {
  if ($("custom").reportValidity()) act("POST", "protection/enable", { seconds: Number($("custom").value) });
};
