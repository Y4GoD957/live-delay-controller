"use strict";

let editing = null;
let platformsShown = "";

function platformRow(p) {
  const detail = p.lastError || (p.hasStreamKey ? "" : t("platform.noKey"));
  const state = element("td", { className: "state-" + p.state, textContent: t("state." + p.state) });
  if (detail) state.append(element("span", { className: "detail", textContent: detail }));

  const action = (label, onclick) => element("button", { textContent: t(label), onclick });
  const actions = element("td", {},
    action(p.enabled ? "platform.disable" : "platform.enable", () =>
      act("PUT", "platforms/" + p.id, { name: p.name, url: p.url, enabled: !p.enabled })),
    action("platform.test", async () => {
      const result = await act("POST", `platforms/${p.id}/test`);
      if (result) toast(result.reachable ? `${t("platform.reachable")} ${result.milliseconds} ms` : result.error);
    }),
    action("platform.edit", () => openPlatform(p)),
    action("platform.remove", async () => {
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

PAGES.platforms = {
  render({ platforms, outputsRunning }) {
    $("start-outputs").disabled = outputsRunning;
    $("stop-outputs").disabled = !outputsRunning;
    // rebuild only on change, so buttons stay clickable
    const serialized = language + JSON.stringify(platforms);
    if (serialized === platformsShown) return;
    platformsShown = serialized;
    const empty = () => element("tr", {}, element("td", { textContent: t("platform.none"), colSpan: 7 }));
    $("platforms").replaceChildren(...(platforms.length ? platforms.map(platformRow) : [empty()]));
  },
};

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
$("start-outputs").onclick = () => act("POST", "outputs/start");
for (const [id, text] of [["stop-outputs", "confirm.stop"], ["emergency", "confirm.emergency"]]) {
  $(id).onclick = async () => {
    if (await confirmAction(t(text))) await act("POST", "outputs/stop", { confirm: true });
  };
}
