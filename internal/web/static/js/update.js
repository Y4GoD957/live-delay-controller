"use strict";

// Updates, on the About page. The application only contacts GitHub when asked,
// or once a day if the user turns automatic checks on.

let updateState = null;
let updateAskedAt = 0;

const UPDATE_WORKING = ["checking", "downloading", "installing"];

function showUpdate(state) {
  updateState = state;
  const { status, latest, installable, error, current } = state;
  const newer = latest && ["available", "downloading", "ready", "installing"].includes(status);

  let message = "";
  if (error) message = t("update.error." + error);
  else if (current === "dev") message = t("update.dev");
  else if (status === "checking") message = t("update.checking");
  else if (status === "upToDate") message = t(settings.updates.channel === "stable" ? "update.noneStable" : "update.upToDate");
  else if (status === "available") message = fill("update.available", { version: latest.version });
  else if (status === "downloading") message = fill("update.downloading", { percent: Math.round(state.progress * 100) });
  else if (status === "ready") message = fill("update.ready", { version: latest.version });
  else if (status === "installing") message = t("update.installing");
  text("update-message", message);
  $("update-message").dataset.tone = error ? "bad" : "";

  $("update-progress").hidden = status !== "downloading";
  $("update-progress").value = state.progress;
  $("update-check").disabled = UPDATE_WORKING.includes(status) || current === "dev";
  $("update-download").hidden = !(newer && installable && status === "available");
  $("update-install").hidden = !(installable && status === "ready");
  $("update-portable").hidden = !(newer && !installable);
  $("update-release").hidden = !newer;
  if (newer) {
    text("update-notes", latest.notes);
    $("update-page").textContent = latest.page;
  }

  const about = document.querySelector('#nav [data-page="about"]');
  about.toggleAttribute("data-new", Boolean(newer));
  about.setAttribute("aria-description", newer ? fill("update.available", { version: latest.version }) : "");
}

async function readUpdate() {
  updateAskedAt = Date.now();
  showUpdate(await request("GET", "update"));
}

// followUpdate keeps the page current while something is in progress, and finds
// out about automatic checks from time to time.
function followUpdate() {
  if (!settings) return;
  const wait = updateState && UPDATE_WORKING.includes(updateState.status) ? 700 : 60000;
  if (Date.now() - updateAskedAt > wait) readUpdate().catch(() => {});
}

async function updateAction(path) {
  try {
    showUpdate(await request("POST", "update/" + path));
  } catch (error) {
    await readUpdate().catch(() => {});
    const known = t("update.error." + error.message);
    toast(known.startsWith("update.") ? error.message : known);
  }
}

async function saveUpdatePreferences() {
  const updates = { channel: $("update-channel").value, automatic: $("update-automatic").checked };
  try {
    settings = await request("PUT", "settings", { updates }, updatesBase);
    toast(t("saved"));
  } catch (error) {
    toast(error.message);
  }
  showUpdatePreferences();
}

let updatesBase; // the revision the controls were filled with

function showUpdatePreferences() {
  updatesBase = settings.revision;
  $("update-channel").value = settings.updates.channel;
  $("update-automatic").checked = settings.updates.automatic;
  $("update-experimental").hidden = settings.updates.channel === "stable";
}

PAGES.about = {
  async load() {
    await loadVersion();
    await loadPreferences();
    showUpdatePreferences();
    await readUpdate();
  },
};

$("update-channel").onchange = saveUpdatePreferences;
$("update-automatic").onchange = saveUpdatePreferences;
$("update-check").onclick = () => {
  if (updateState) showUpdate({ ...updateState, status: "checking", error: "" });
  updateAction("check");
};
$("update-download").onclick = () => updateAction("download");
$("update-install").onclick = async () => {
  if (await confirmAction(t("update.confirm"), t("update.install"))) await updateAction("install");
};
$("update-copy").onclick = () => copyText($("update-page").textContent);
