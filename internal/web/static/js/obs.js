"use strict";

function ruleRow(rule) {
  const scene = element("input", { value: rule.scene || "", placeholder: t("obs.scene"), required: true });
  scene.setAttribute("list", "obs-scenes");
  scene.setAttribute("aria-label", t("obs.scene"));
  const action = element("select", {}, ...["live", "delay", "protect"].map((value) =>
    element("option", { value, textContent: t("rule." + value) })));
  action.value = rule.action || "protect";
  action.setAttribute("aria-label", t("obs.ruleAction"));
  const time = element("input", { type: "number", min: 0, value: rule.seconds || 0, title: t("hotkey.seconds") });
  time.setAttribute("aria-label", t("hotkey.seconds"));
  const row = element("div", { className: "line" }, scene, action, time);
  const remove = element("button", { type: "button", className: "icon-only", title: t("platform.remove"), onclick: () => row.remove() }, icon("x"));
  remove.setAttribute("aria-label", t("platform.remove"));
  row.append(remove);
  row.read = () => ({ scene: scene.value.trim(), action: action.value, seconds: Number(time.value) });
  return row;
}

let obsBase; // the revision the form was filled with

async function loadOBS() {
  const obs = await request("GET", "obs");
  obsBase = obs.revision;
  $("obs-enabled").checked = obs.enabled;
  $("obs-address").value = obs.address;
  $("obs-password").value = "";
  $("obs-password").placeholder = obs.hasPassword ? t("platform.keepKey") : "";
  $("obs-forget").checked = false;
  $("obs-automation").checked = obs.sceneAutomation;
  $("obs-rules").replaceChildren(...obs.sceneRules.map(ruleRow));
  $("obs-scenes").replaceChildren(...(obs.status.scenes || []).map((value) => element("option", { value })));
  const install = await request("GET", "obs/install");
  text("obs-install", t(install.found ? "obs.found" : "obs.notFound"));
  $("obs-install").title = install.path;
}

async function saveOBS() {
  if (!$("obs-form").reportValidity()) return false;
  const body = {
    enabled: $("obs-enabled").checked,
    address: $("obs-address").value.trim(),
    password: $("obs-password").value,
    forgetPassword: $("obs-forget").checked,
    sceneAutomation: $("obs-automation").checked,
    sceneRules: [...$("obs-rules").children].map((row) => row.read()),
  };
  if (!(await act("PUT", "obs", body, obsBase))) return false;
  await loadOBS();
  return true;
}

$("obs-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (await saveOBS()) toast(t("saved"));
});

// testing saves first, then watches whether the WebSocket connects
$("obs-test").onclick = async () => {
  $("obs-enabled").checked = true;
  if (!(await saveOBS())) return;
  toast(t("platform.testing"));
  for (let attempt = 0; attempt < 12; attempt++) {
    await new Promise((resolve) => setTimeout(resolve, 500));
    if (status && status.obs.connected) return toast(t("obs.connected"));
  }
  toast(t("advice.websocket"));
};

$("obs-add-rule").onclick = () => $("obs-rules").append(ruleRow({}));
$("copy-server").onclick = () => copyText($("server").textContent);

PAGES.obs = {
  load: loadOBS,
  render({ ingest, obs }) {
    text("server", ingest.server);
    badge("obs-video", ingest.publishing ? "good" : "", ingest.publishing ? "circle-check" : "circle",
      t(ingest.publishing ? "pill.obsReceiving" : "pill.obsWaiting"));
    text("obs-bitrate", ingest.publishing ? bitrate(ingest.bitrateBps) : "–");
    text("obs-uptime", duration(ingest.uptimeSeconds));

    const state = !obs.enabled ? "disabled" : obs.connected ? "connected" : "connecting";
    badge("obs-status", obs.connected ? "good" : obs.enabled ? "warn" : "",
      obs.connected ? "circle-check" : obs.enabled ? "loader-circle" : "circle", t("obs." + state));
    $("obs-details").hidden = !obs.connected;
    text("obs-version", obs.version || "–");
    text("obs-scene", obs.scene || "–");
    text("obs-streaming", t(obs.streaming ? "yes" : "no"));
    text("obs-recording", t(obs.recording ? "yes" : "no"));
    const problem = obs.enabled && !obs.connected && obs.lastError;
    $("obs-error").hidden = !problem;
    if (problem) {
      text("obs-error", t("advice.websocket"));
      $("obs-error").title = obs.lastError;
    }
  },
};
