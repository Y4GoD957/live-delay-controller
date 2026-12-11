"use strict";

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
    toast(t("saved"));
    await loadOBS();
  }
});
$("obs-add-rule").onclick = () => $("obs-rules").append(ruleRow({}));

PAGES.obs = {
  load: loadOBS,
  render({ ingest, obs }) {
    text("server", ingest.server);
    const parts = [t("obs." + (!obs.enabled ? "disabled" : obs.connected ? "connected" : "connecting"))];
    if (obs.connected) {
      parts.push(obs.version, obs.scene);
      if (obs.streaming) parts.push(t("obs.streaming"));
      if (obs.recording) parts.push(t("obs.recording"));
    } else if (obs.lastError) parts.push(obs.lastError);
    text("obs-status", parts.filter(Boolean).join(" · "));
  },
};
