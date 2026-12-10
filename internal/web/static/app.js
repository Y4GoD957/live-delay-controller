"use strict";

const $ = (id) => document.getElementById(id);

// The token arrives in the URL fragment, which is never sent to a server.
const fragment = new URLSearchParams(location.hash.slice(1));
if (fragment.has("token")) sessionStorage.setItem("token", fragment.get("token"));
if (fragment.has("page")) sessionStorage.setItem("page", fragment.get("page"));
if (location.hash) history.replaceState(null, "", location.pathname);

let status = null;
let settings = null;
let platformsShown = "";
let editing = null;
let actionError = "";

async function request(method, path, body) {
  const response = await fetch("/api/" + path, {
    method,
    headers: { Authorization: "Bearer " + (sessionStorage.getItem("token") || "") },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(data.error || response.statusText);
  }
  if (response.status === 204) return null;
  return response.headers.get("Content-Type") === "image/png" ? response.blob() : response.json();
}

async function act(method, path, body) {
  try {
    const result = await request(method, path, body);
    actionError = "";
    await refresh();
    return result === null ? true : result;
  } catch (error) {
    actionError = error.message;
    await refresh();
    return false;
  }
}

function notice(text) {
  $("notice").textContent = text;
  $("notice").hidden = false;
  clearTimeout(notice.timer);
  notice.timer = setTimeout(() => ($("notice").hidden = true), 4000);
}

const seconds = (value) => (value < 10 ? value.toFixed(1) : Math.round(value)) + " s";
const bitrate = (bps) => (bps ? (bps / 1e6).toFixed(2) + " Mbps" : "–");
const megabytes = (bytes) => Math.round(bytes / 1048576) + " MB";

function duration(total) {
  if (!total) return "–";
  const pad = (n) => String(Math.floor(n)).padStart(2, "0");
  return pad(total / 3600) + ":" + pad((total / 60) % 60) + ":" + pad(total % 60);
}

function element(tag, properties = {}, ...children) {
  const node = Object.assign(document.createElement(tag), properties);
  node.append(...children);
  return node;
}

// ---- pages ----

function showPage(name) {
  if (!document.querySelector(`.page[data-name="${name}"]`)) name = "overview";
  sessionStorage.setItem("page", name);
  for (const page of document.querySelectorAll(".page")) page.hidden = page.dataset.name !== name;
  for (const button of document.querySelectorAll("#nav [data-page]")) {
    button.classList.toggle("selected", button.dataset.page === name);
  }
  const load = { obs: loadOBS, transition: loadTransition, hotkeys: loadHotkeys, settings: loadSettings, logs: loadLogs, about: loadAbout }[name];
  if (load) load().catch((error) => notice(error.message));
}

// ---- live status ----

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
        const button = element("button", { textContent: value + " s", onclick: () => act("POST", "delay/set", { seconds: value }) });
        button.dataset.seconds = value;
        return button;
      }));
    }
    for (const button of box.children) {
      const value = Number(button.dataset.seconds);
      button.disabled = value > delay.maxSeconds;
      button.classList.toggle("selected", value === delay.requestedSeconds);
    }
  }
  $("custom").max = delay.maxSeconds;
}

function platformRow(p) {
  const detail = p.lastError || (p.hasStreamKey ? "" : t("platform.noKey"));
  const state = element("td", { className: "state-" + p.state, textContent: t("state." + p.state) });
  if (detail) state.append(element("span", { className: "detail", textContent: detail }));

  const button = (label, onclick) => element("button", { textContent: t(label), onclick });
  const actions = element("td", {},
    button(p.enabled ? "platform.disable" : "platform.enable", () =>
      act("PUT", "platforms/" + p.id, { name: p.name, url: p.url, enabled: !p.enabled })),
    button("platform.test", async () => {
      const result = await act("POST", `platforms/${p.id}/test`);
      if (result) notice(result.reachable ? `${t("platform.reachable")} ${result.milliseconds} ms` : result.error);
    }),
    button("platform.edit", () => openPlatform(p)),
    button("platform.remove", async () => {
      if (await confirmAction(`${p.name}: ${t("confirm.remove")}`)) await act("DELETE", "platforms/" + p.id);
    }));

  return element("tr", {},
    element("td", { textContent: p.name + (p.enabled ? "" : ` (${t("platform.disabled")})`) }),
    element("td", { className: "url", textContent: p.url }),
    state,
    element("td", { textContent: bitrate(p.bitrateBps) }),
    element("td", { textContent: duration(p.uptimeSeconds) }),
    element("td", { textContent: String(p.dropped) }),
    actions);
}

function renderPlatforms(list) {
  // rebuild only on change, so buttons stay clickable
  const serialized = language + JSON.stringify(list);
  if (serialized === platformsShown) return;
  platformsShown = serialized;

  const empty = () => element("tr", {}, element("td", { textContent: t("platform.none"), colSpan: 7 }));
  $("platforms").replaceChildren(...(list.length ? list.map(platformRow) : [empty()]));
  $("overview-platforms").replaceChildren(...(list.length ? list.map((p) =>
    element("li", {},
      element("span", { textContent: p.name }),
      element("span", { className: "state-" + p.state, textContent: p.enabled ? t("state." + p.state) : t("platform.disabled") }))) :
    [element("li", { textContent: t("platform.none") })]));
}

function render() {
  const { delay, buffer, ingest, metrics, obs } = status;
  const mode = modeOf(delay, ingest.publishing);

  for (const id of ["mode", "mode-pill"]) {
    $(id).textContent = t("mode." + mode);
    $(id).dataset.state = mode;
  }
  $("applied").textContent = delay.covering ? "—" : seconds(delay.appliedSeconds);
  $("requested").textContent = seconds(delay.requestedSeconds);
  $("buffered").textContent = seconds(buffer.seconds);
  $("remaining").textContent = delay.remainingSeconds > 0 ? seconds(delay.remainingSeconds) : "–";
  const onAir = delay.covering ? "screen" : ingest.publishing || delay.state === "delayed" ? "game" : "nothing";
  $("on-air").textContent = t("air." + onAir);
  const exposed = delay.exposed && onAir === "game";
  $("exposed").textContent = t(exposed ? "yes" : "no");
  $("exposed").className = exposed ? "bad" : "good";
  $("receiving").textContent = status.outputsRunning ? t(delay.receiving ? "all" : "notAll") : "–";
  const pending = delay.progress < 1 && delay.requestedSeconds > 0;
  $("progress").hidden = !pending;
  $("progress-bar").style.width = delay.progress * 100 + "%";
  $("unprotect").disabled = delay.protection === "disabled";

  $("ingest-pill").textContent = t(ingest.publishing ? "pill.obsReceiving" : "pill.obsWaiting");
  $("ingest-pill").classList.toggle("on", ingest.publishing);
  $("outputs-pill").textContent = t(status.outputsRunning ? "pill.outputsOn" : "pill.outputsOff");
  $("outputs-pill").classList.toggle("on", status.outputsRunning);
  $("obs-pill").hidden = !obs.enabled;
  $("obs-pill").textContent = obs.connected ? `OBS: ${obs.scene || "…"}` : "OBS WebSocket: " + t("obs.connecting");
  $("obs-pill").classList.toggle("on", obs.connected);
  $("start-outputs").disabled = status.outputsRunning;
  $("stop-outputs").disabled = !status.outputsRunning;

  $("uptime").textContent = duration(ingest.uptimeSeconds);
  const cpu = (metrics.cpuPercent / metrics.logicalCpus).toFixed(1) + " %";
  for (const [id, value] of [["in", bitrate(metrics.ingestBps)], ["out", bitrate(metrics.outgoingBps)],
    ["cpu", cpu], ["memory", megabytes(metrics.memoryBytes)]]) {
    $(id).textContent = value;
    $("p-" + id).textContent = value;
  }
  $("active").textContent = status.platforms.filter((p) => p.state === "connected").length + " / " +
    status.platforms.filter((p) => p.enabled).length;
  $("buffer-bytes").textContent = megabytes(buffer.bytes) + " / " + megabytes(buffer.maxBytes);
  $("buffer-bar").style.width = Math.min(100, (buffer.seconds / delay.maxSeconds) * 100) + "%";
  $("repairs").textContent = metrics.timelineClamps + " / " + metrics.bufferResyncs;
  $("server").textContent = ingest.server;

  const parts = [t("obs." + (!obs.enabled ? "disabled" : obs.connected ? "connected" : "connecting"))];
  if (obs.connected) {
    parts.push(obs.version, obs.scene);
    if (obs.streaming) parts.push(t("obs.streaming"));
    if (obs.recording) parts.push(t("obs.recording"));
  } else if (obs.lastError) parts.push(obs.lastError);
  $("obs-status").textContent = parts.filter(Boolean).join(" · ");

  renderPresets(delay);
  renderPlatforms(status.platforms);

  const warning = delay.warning ? t(delay.warning) : "";
  const message = actionError || warning || ingest.lastError || "";
  $("banner").textContent = message;
  $("banner").hidden = !message;
}

let eventsAt = 0;

async function refresh() {
  try {
    if (!settings) await loadPreferences();
    status = await request("GET", "status");
    render();
    if (Date.now() - eventsAt > 3000) {
      eventsAt = Date.now();
      await renderEvents();
    }
  } catch (error) {
    $("banner").textContent = `${t("unreachable")} (${error.message})`;
    $("banner").hidden = false;
  }
}

async function renderEvents() {
  const entries = (await request("GET", "logs")).filter((e) => e.level !== "INFO" && e.level !== "DEBUG").slice(-5).reverse();
  $("events").replaceChildren(...(entries.length ? entries.map((e) =>
    element("li", { textContent: `${new Date(e.time).toLocaleTimeString(language)} ${e.message} ${e.details || ""}` })) :
    [element("li", { textContent: "–" })]));
}

async function loadPreferences() {
  settings = await request("GET", "settings");
  language = settings.interface.language;
  platformsShown = "";
  translate();
}

// ---- dialogs ----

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
  $("dialog-title").textContent = t(platform ? "platform.editTitle" : "platform.addTitle");
  $("p-key").placeholder = platform && platform.hasStreamKey ? t("platform.keepKey") : "";
  if (platform) {
    $("p-name").value = platform.name;
    $("p-url").value = platform.url;
    $("p-enabled").checked = platform.enabled;
  }
  $("platform-dialog").showModal();
}

// ---- OBS ----

function ruleRow(rule) {
  const scene = element("input", { value: rule.scene || "", placeholder: t("obs.scene"), required: true });
  scene.setAttribute("list", "obs-scenes");
  const action = element("select", {}, ...["live", "delay", "protect"].map((value) =>
    element("option", { value, textContent: t("rule." + value) })));
  action.value = rule.action || "protect";
  const time = element("input", { type: "number", min: 0, value: rule.seconds || 0, title: t("hotkey.seconds") });
  const row = element("div", { className: "row line" }, scene, action, time);
  row.append(element("button", { type: "button", textContent: "✕", onclick: () => row.remove() }));
  row.read = () => ({ scene: scene.value.trim(), action: action.value, seconds: Number(time.value) });
  return row;
}

async function loadOBS() {
  const obs = await request("GET", "obs");
  $("obs-enabled").checked = obs.enabled;
  $("obs-address").value = obs.address;
  $("obs-password").value = "";
  $("obs-password").placeholder = obs.hasPassword ? t("platform.keepKey") : "";
  $("obs-forget").checked = false;
  $("obs-automation").checked = obs.sceneAutomation;
  $("obs-rules").replaceChildren(...obs.sceneRules.map(ruleRow));
  $("obs-scenes").replaceChildren(...(obs.status.scenes || []).map((value) => element("option", { value })));
}

$("obs-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const body = {
    enabled: $("obs-enabled").checked,
    address: $("obs-address").value.trim(),
    password: $("obs-password").value,
    forgetPassword: $("obs-forget").checked,
    sceneAutomation: $("obs-automation").checked,
    sceneRules: [...$("obs-rules").children].map((row) => row.read()),
  };
  if (await act("PUT", "obs", body)) {
    notice(t("saved"));
    await loadOBS();
  }
});
$("obs-add-rule").onclick = () => $("obs-rules").append(ruleRow({}));

// ---- transition screen ----

const transitionBody = () => ({
  text: $("t-text").value,
  backgroundColor: $("t-color").value,
  logoPath: $("t-logo").value.trim(),
  textColor: $("t-ink").value,
  textSize: Number($("t-size").value),
  textAlign: $("t-align").value,
  imagePath: $("t-background").value.trim(),
  audioPath: $("t-audio").value.trim(),
  countdown: $("t-countdown").checked,
  startup: $("t-startup").checked,
});

async function preview() {
  const blob = await act("POST", "transition/preview", transitionBody());
  if (!blob) return;
  URL.revokeObjectURL($("t-image").src);
  $("t-image").src = URL.createObjectURL(blob);
  $("t-image").hidden = false;
}

async function loadTransition() {
  const screen = await request("GET", "transition");
  $("t-text").value = screen.text;
  $("t-color").value = screen.backgroundColor;
  $("t-logo").value = screen.logoPath;
  $("t-ink").value = screen.textColor;
  $("t-size").value = screen.textSize;
  $("t-align").value = screen.textAlign;
  $("t-background").value = screen.imagePath;
  $("t-audio").value = screen.audioPath;
  $("t-countdown").checked = screen.countdown;
  $("t-startup").checked = screen.startup;
  await preview();
}

$("t-preview").onclick = preview;
$("transition-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (await act("PUT", "transition", transitionBody())) {
    notice(t("saved"));
    await preview();
  }
});

// ---- hotkeys ----

const KEY_NAMES = { PageUp: "PageUp", PageDown: "PageDown", End: "End", Home: "Home", Insert: "Insert", Delete: "Delete", Pause: "Pause" };

function comboOf(event) {
  let key = KEY_NAMES[event.code] || "";
  if (/^F\d{1,2}$/.test(event.code)) key = event.code;
  else if (/^Key[A-Z]$/.test(event.code)) key = event.code.slice(3);
  else if (/^Digit\d$/.test(event.code)) key = event.code.slice(5);
  else if (/^Numpad\d$/.test(event.code)) key = "Num" + event.code.slice(6);
  if (!key) return "";
  return [event.ctrlKey && "Ctrl", event.altKey && "Alt", event.shiftKey && "Shift", event.metaKey && "Win", key]
    .filter(Boolean).join("+");
}

function hotkeyRow(hotkey) {
  const keys = element("input", { value: hotkey.keys || "", placeholder: t("hotkey.keys"), required: true });
  keys.addEventListener("keydown", (event) => {
    if (event.key === "Tab") return;
    event.preventDefault();
    const combo = comboOf(event);
    if (combo) keys.value = combo;
  });
  const action = element("select", {}, ...["enable", "disable", "toggle", "protect", "increase", "decrease"].map((value) =>
    element("option", { value, textContent: t("action.name." + value) })));
  action.value = hotkey.action || "toggle";
  const time = element("input", { type: "number", min: 0, value: hotkey.seconds || 0, title: t("hotkey.seconds") });
  const active = element("input", { type: "checkbox", checked: !hotkey.disabled });
  const row = element("div", { className: "row line" }, keys, action, time,
    element("label", { className: "check" }, active, " " + t("hotkey.active")));
  row.append(element("button", { type: "button", textContent: "✕", onclick: () => row.remove() }));
  row.read = () => ({ keys: keys.value, action: action.value, seconds: Number(time.value), disabled: !active.checked });
  return row;
}

async function showHotkeyProblems() {
  const problems = await request("GET", "hotkeys/problems");
  $("hotkey-problems").replaceChildren(...problems.map((text) => element("li", { textContent: text })));
}

let hotkeyTesting = false;
function showHotkeyTest(test) {
  hotkeyTesting = test.active;
  $("hotkey-test").textContent = t(test.active ? "hotkey.testStop" : "hotkey.testStart");
  $("hotkey-test-left").textContent = test.active ? Math.ceil(test.remainingSeconds) + " s" : "";
  $("hotkey-presses").replaceChildren(...test.presses.slice().reverse().map((press) => element("li", {
    textContent: [new Date(press.at).toLocaleTimeString(), press.keys, press.window, press.screen].filter(Boolean).join(" · "),
  })));
}
$("hotkey-test").onclick = async () => showHotkeyTest(await request("PUT", "hotkeys/test", { enabled: !hotkeyTesting }));
setInterval(async () => {
  if (hotkeyTesting) showHotkeyTest(await request("GET", "hotkeys/test"));
}, 1000);

async function loadHotkeys() {
  showHotkeyTest(await request("GET", "hotkeys/test"));
  await loadPreferences();
  $("hotkey-rows").replaceChildren(...settings.hotkeys.map(hotkeyRow));
  await showHotkeyProblems();
}

$("hotkey-add").onclick = () => $("hotkey-rows").append(hotkeyRow({}));
$("hotkey-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const hotkeys = [...$("hotkey-rows").children].map((row) => row.read());
  if (await act("PUT", "settings", { hotkeys })) {
    notice(t("saved"));
    await loadHotkeys();
  }
});

// ---- settings, logs, about ----

async function loadSettings() {
  await loadPreferences();
  const autostart = await request("GET", "autostart");
  $("s-autostart-row").hidden = !autostart.supported;
  $("s-autostart").checked = autostart.enabled;
  $("s-language").value = settings.interface.language;
  $("s-minimized").checked = settings.interface.startMinimized;
  $("s-notifications").checked = settings.interface.notifications;
  $("s-notify-delay").checked = settings.interface.notifyDelay;
  $("s-notify-connections").checked = settings.interface.notifyConnections;
  $("s-sounds").checked = settings.interface.hotkeySounds;
  $("s-default").value = settings.defaultDelaySeconds;
  $("s-protection").value = settings.protectionDelaySeconds;
  $("s-presets").value = settings.presets.join(", ");
  $("s-autooutputs").checked = settings.autoStartOutputs;
  $("s-maxdelay").value = settings.maxDelaySeconds;
  $("s-maxmemory").value = settings.maxBufferMB;
  $("s-retry-initial").value = settings.retryInitialSeconds;
  $("s-retry-max").value = settings.retryMaxSeconds;
  $("s-retry-attempts").value = settings.retryMaxAttempts;
  $("s-loglevel").value = settings.logLevel;
}

$("settings-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const number = (id) => Number($(id).value);
  const body = {
    interface: {
      language: $("s-language").value,
      startMinimized: $("s-minimized").checked,
      notifications: $("s-notifications").checked,
      notifyDelay: $("s-notify-delay").checked,
      notifyConnections: $("s-notify-connections").checked,
      hotkeySounds: $("s-sounds").checked,
    },
    defaultDelaySeconds: number("s-default"),
    protectionDelaySeconds: number("s-protection"),
    presets: $("s-presets").value.split(",").map((v) => Number(v.trim())).filter(Boolean).sort((a, b) => a - b),
    autoStartOutputs: $("s-autooutputs").checked,
    maxDelaySeconds: number("s-maxdelay"),
    maxBufferMB: number("s-maxmemory"),
    retryInitialSeconds: number("s-retry-initial"),
    retryMaxSeconds: number("s-retry-max"),
    retryMaxAttempts: number("s-retry-attempts"),
    logLevel: $("s-loglevel").value,
  };
  if (!(await act("PUT", "settings", body))) return;
  if (!$("s-autostart-row").hidden) await act("PUT", "autostart", { enabled: $("s-autostart").checked });
  await loadSettings();
  notice(t("saved"));
});

async function loadLogs() {
  const entries = await request("GET", "logs");
  $("log-rows").replaceChildren(...entries.reverse().map((e) => element("tr", { className: "level-" + e.level },
    element("td", { textContent: new Date(e.time).toLocaleTimeString(language) }),
    element("td", { textContent: e.level }),
    element("td", { textContent: e.message }),
    element("td", { className: "url", textContent: e.details || "" }))));
}

async function loadAbout() {
  $("version").textContent = (await request("GET", "about")).version || "–";
}

// ---- wiring ----

$("platform-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const body = {
    name: $("p-name").value,
    url: $("p-url").value,
    streamKey: $("p-key").value,
    enabled: $("p-enabled").checked,
  };
  try {
    await request(editing ? "PUT" : "POST", editing ? "platforms/" + editing.id : "platforms", body);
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
$("p-reveal").addEventListener("change", () => ($("p-key").type = $("p-reveal").checked ? "text" : "password"));
$("p-cancel").onclick = () => $("platform-dialog").close();
$("add-platform").onclick = () => openPlatform(null);

for (const button of document.querySelectorAll("[data-post]")) button.onclick = () => act("POST", button.dataset.post);
for (const button of document.querySelectorAll("#nav [data-page]")) button.onclick = () => showPage(button.dataset.page);

$("custom-form").addEventListener("submit", (event) => {
  event.preventDefault();
  act("POST", "delay/set", { seconds: Number($("custom").value) });
});
$("custom-protect").onclick = () => {
  if ($("custom").reportValidity()) act("POST", "protection/enable", { seconds: Number($("custom").value) });
};
$("start-outputs").onclick = () => act("POST", "outputs/start");
for (const [id, text] of [["stop-outputs", "confirm.stop"], ["emergency", "confirm.emergency"]]) {
  $(id).onclick = async () => {
    if (await confirmAction(t(text))) await act("POST", "outputs/stop", { confirm: true });
  };
}

async function loop() {
  await refresh();
  setTimeout(loop, 500);
}

translate();
const first = sessionStorage.getItem("page") || "overview";
refresh().then(() => {
  showPage(first);
  loop();
});
