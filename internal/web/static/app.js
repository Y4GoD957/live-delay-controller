"use strict";

const PRESETS = [0, 5, 10, 15, 30, 60, 120, 180, 300, 600];
const $ = (id) => document.getElementById(id);

// The token arrives in the URL fragment, which is never sent to a server.
const fragment = new URLSearchParams(location.hash.slice(1));
if (fragment.has("token")) {
  sessionStorage.setItem("token", fragment.get("token"));
  history.replaceState(null, "", location.pathname);
}

let platforms = [];
let editing = null;
let actionError = "";

async function api(method, path, body) {
  const response = await fetch("/api/" + path, {
    method,
    headers: { Authorization: "Bearer " + (sessionStorage.getItem("token") || "") },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = response.status === 204 ? null : await response.json();
  if (!response.ok) throw new Error(data.error || response.statusText);
  return data;
}

async function act(method, path, body) {
  try {
    await api(method, path, body);
    actionError = "";
  } catch (error) {
    actionError = error.message;
  }
  await refresh();
}

const seconds = (value) => (value < 10 ? value.toFixed(1) : Math.round(value)) + " s";
const bitrate = (bps) => (bps ? (bps / 1e6).toFixed(2) + " Mbps" : "–");
const megabytes = (bytes) => Math.round(bytes / 1048576) + " MB";

function duration(total) {
  if (!total) return "–";
  const pad = (n) => String(Math.floor(n)).padStart(2, "0");
  return pad(total / 3600) + ":" + pad((total / 60) % 60) + ":" + pad(total % 60);
}

function showBanner(message) {
  $("banner").textContent = message;
  $("banner").hidden = !message;
}

function renderPresets(delay) {
  const box = $("presets");
  if (!box.childElementCount) {
    for (const value of PRESETS) {
      const button = document.createElement("button");
      button.textContent = value === 0 ? "0 s" : value + " s";
      button.dataset.seconds = value;
      button.onclick = () => act("POST", "delay/set", { seconds: value });
      box.append(button);
    }
  }
  for (const button of box.children) {
    const value = Number(button.dataset.seconds);
    button.disabled = value > delay.maxSeconds;
    button.classList.toggle("selected", value === delay.requestedSeconds);
  }
  $("custom").max = delay.maxSeconds;
}

function cell(row, text, className) {
  const td = row.insertCell();
  td.textContent = text;
  if (className) td.className = className;
  return td;
}

function renderPlatforms(list) {
  const rows = list.map((p) => {
    const row = document.createElement("tr");
    cell(row, p.name + (p.enabled ? "" : " (disabled)"));
    cell(row, p.url, "url");
    const state = cell(row, p.state, "state-" + p.state);
    const detail = p.lastError || (p.hasStreamKey ? "" : "no stream key stored");
    if (detail) {
      const note = document.createElement("span");
      note.className = "detail";
      note.textContent = detail;
      state.append(note);
    }
    cell(row, bitrate(p.bitrateBps));
    cell(row, duration(p.uptimeSeconds));
    cell(row, String(p.dropped));

    const actions = row.insertCell();
    const add = (label, handler) => {
      const button = document.createElement("button");
      button.textContent = label;
      button.onclick = handler;
      actions.append(button);
    };
    add(p.enabled ? "Disable" : "Enable", () =>
      act("PUT", "platforms/" + p.id, { name: p.name, url: p.url, enabled: !p.enabled }));
    add("Edit", () => openPlatform(p));
    add("Remove", async () => {
      if (await confirmAction(`Remove “${p.name}” and delete its stored stream key? Its broadcast ends.`)) {
        await act("DELETE", "platforms/" + p.id);
      }
    });
    return row;
  });

  if (!rows.length) {
    const row = document.createElement("tr");
    cell(row, "No platforms configured yet.").colSpan = 7;
    rows.push(row);
  }
  $("platforms").replaceChildren(...rows);
}

function render(status) {
  const { delay, buffer, ingest, metrics } = status;

  $("mode").textContent = delay.state.toUpperCase();
  $("mode").dataset.state = delay.state;
  $("applied").textContent = seconds(delay.appliedSeconds);
  $("requested").textContent = seconds(delay.requestedSeconds);
  $("uptime").textContent = duration(ingest.uptimeSeconds);

  const pending = delay.state === "buffering" || delay.state === "transition";
  $("progress").hidden = !pending;
  $("progress-bar").style.width = delay.progress * 100 + "%";
  $("progress-text").textContent = "Applies in about " + seconds(delay.remainingSeconds);

  $("ingest-pill").textContent = ingest.publishing ? "OBS: receiving" : "OBS: waiting";
  $("ingest-pill").classList.toggle("on", ingest.publishing);
  $("outputs-pill").textContent = "Outputs: " + (status.outputsRunning ? "running" : "stopped");
  $("outputs-pill").classList.toggle("on", status.outputsRunning);
  $("start-outputs").disabled = status.outputsRunning;
  $("stop-outputs").disabled = !status.outputsRunning;

  $("buffered").textContent = seconds(buffer.seconds);
  $("buffer-bytes").textContent = megabytes(buffer.bytes) + " / " + megabytes(buffer.maxBytes);
  $("buffer-bar").style.width = Math.min(100, (buffer.seconds / delay.maxSeconds) * 100) + "%";
  $("memory").textContent = megabytes(metrics.memoryBytes);
  $("cpu").textContent = (metrics.cpuPercent / metrics.logicalCpus).toFixed(1) + " %";
  $("in").textContent = bitrate(metrics.ingestBps);
  $("out").textContent = bitrate(metrics.outgoingBps);
  $("server").textContent = ingest.server;

  renderPresets(delay);

  // rebuild the table only on change, so buttons stay clickable
  const serialized = JSON.stringify(status.platforms);
  if (serialized !== JSON.stringify(platforms) || !$("platforms").childElementCount) {
    platforms = status.platforms;
    renderPlatforms(platforms);
  }

  showBanner(actionError || delay.warning || ingest.lastError || "");
}

async function refresh() {
  try {
    render(await api("GET", "status"));
  } catch (error) {
    showBanner("Cannot reach the controller: " + error.message +
      ". If it was restarted, open the dashboard address it printed.");
  }
}

function confirmAction(text) {
  const dialog = $("confirm-dialog");
  $("confirm-text").textContent = text;
  dialog.returnValue = "no";
  dialog.showModal();
  return new Promise((resolve) =>
    dialog.addEventListener("close", () => resolve(dialog.returnValue === "yes"), { once: true }));
}

function openPlatform(platform) {
  editing = platform || null;
  $("platform-form").reset();
  $("p-error").hidden = true;
  $("p-key").type = "password";
  $("dialog-title").textContent = platform ? "Edit platform" : "Add platform";
  $("p-key").placeholder = platform && platform.hasStreamKey ? "leave empty to keep the stored key" : "";
  if (platform) {
    $("p-name").value = platform.name;
    $("p-url").value = platform.url;
    $("p-enabled").checked = platform.enabled;
  }
  $("platform-dialog").showModal();
}

$("platform-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const body = {
    name: $("p-name").value,
    url: $("p-url").value,
    streamKey: $("p-key").value,
    enabled: $("p-enabled").checked,
  };
  try {
    await api(editing ? "PUT" : "POST", editing ? "platforms/" + editing.id : "platforms", body);
    $("p-key").value = "";
    $("platform-dialog").close();
    await refresh();
  } catch (error) {
    $("p-error").textContent = error.message;
    $("p-error").hidden = false;
  }
});

$("preset").addEventListener("change", () => {
  const option = $("preset").selectedOptions[0];
  if (option.dataset.name) {
    $("p-name").value = option.dataset.name;
    $("p-url").value = option.value;
  }
});
$("p-reveal").addEventListener("change", () => {
  $("p-key").type = $("p-reveal").checked ? "text" : "password";
});
$("p-cancel").onclick = () => $("platform-dialog").close();
$("add-platform").onclick = () => openPlatform(null);

for (const button of document.querySelectorAll("[data-post]")) {
  button.onclick = () => act("POST", button.dataset.post);
}
$("custom-form").addEventListener("submit", (event) => {
  event.preventDefault();
  act("POST", "delay/set", { seconds: Number($("custom").value) });
});

$("start-outputs").onclick = () => act("POST", "outputs/start");
$("stop-outputs").onclick = async () => {
  if (await confirmAction("Stop output? The broadcast ends on every platform.")) {
    await act("POST", "outputs/stop", { confirm: true });
  }
};
$("emergency").onclick = async () => {
  if (await confirmAction("EMERGENCY STOP: cut the broadcast on every platform right now?")) {
    await act("POST", "outputs/stop", { confirm: true });
  }
};

async function loop() {
  await refresh();
  setTimeout(loop, 500);
}
loop();
