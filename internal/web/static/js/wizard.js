"use strict";

// The setup assistant. While it is open the destinations are held, so trying
// the connection from OBS cannot put anything on air.

const STEPS = ["welcome", "obs", "platforms", "delay", "hotkeys", "test", "done"];
let step = 0;

const wizardOpen = () => $("wizard").open;

async function openWizard() {
  step = 0;
  actionError = "";
  // refused when a broadcast is already running, which must stay as it is
  try {
    await request("POST", "outputs/hold", { hold: true });
  } catch {
    // the test step explains the situation
  }
  await fillWizard();
  $("wizard").showModal();
  showStep();
}

// the revisions the assistant's fields were filled with
let wizardBase, wizardScreen;

async function fillWizard() {
  await loadPreferences();
  wizardBase = settings.revision;
  $("w-language").value = settings.interface.language;
  $("w-theme").value = settings.interface.theme;
  $("w-default").value = settings.defaultDelaySeconds;
  $("w-protection").value = settings.protectionDelaySeconds;
  wizardScreen = await request("GET", "transition");
  $("w-text").value = wizardScreen.text;
  const install = await request("GET", "obs/install");
  text("w-install", t(install.found ? "wizard.obsFound" : "wizard.obsNotFound"));
  const problems = await request("GET", "hotkeys/problems");
  $("w-hotkeys").replaceChildren(...settings.hotkeys.filter((h) => !h.disabled).map((h) => element("li", {},
    element("span", {}, ...keycaps(h.keys)),
    element("span", { textContent: t("action.name." + h.action) + (h.seconds ? " " + seconds(h.seconds) : "") }))));
  if (!$("w-hotkeys").children.length) $("w-hotkeys").append(element("li", { className: "muted", textContent: t("hotkey.none") }));
  $("w-problems").hidden = problems.length === 0;
  text("w-problems", t("hotkey.problems") + " " + problems.join("; "));
}

function showStep() {
  const name = STEPS[step];
  for (const section of $("wizard").querySelectorAll("[data-step]")) section.hidden = section.dataset.step !== name;
  [...$("w-progress").children].forEach((dot, i) => dot.toggleAttribute("data-done", i <= step));
  text("w-title", t("wizard." + name));
  text("w-count", fill("wizard.count", { step: step + 1, total: STEPS.length }));
  $("w-back").disabled = step === 0;
  text("w-next", t(step === STEPS.length - 1 ? "wizard.finish" : "wizard.next"));
  $("wizard").querySelector("[data-wizard=skip]").hidden = step === STEPS.length - 1;
  renderWizard();
}

// renderWizard shows what is true right now in the open step.
function renderWizard() {
  if (!wizardOpen() || !status) return;
  const { ingest, platforms, outputsRunning, outputsHeld } = status;
  text("w-server", ingest.server);
  const video = ["wizard.videoNo", "wizard.videoYes"][Number(ingest.publishing)];
  for (const id of ["w-video", "w-test-video"]) {
    badge(id, ingest.publishing ? "good" : "", ingest.publishing ? "circle-check" : "circle", t(video));
  }
  badge("w-test-safe", outputsRunning ? "bad" : "good", outputsRunning ? "radio" : "shield-check",
    t(outputsRunning ? "wizard.onAir" : "wizard.nothingSent"));
  badge("w-test-engine", "good", "circle-check", t("bar.engine"));
  $("w-platforms").replaceChildren(...(platforms.length ? platforms.map((p) => element("li", {},
    element("span", { textContent: p.name }), element("span", { className: "muted url", textContent: p.url }))) :
    [element("li", { className: "muted", textContent: t("platform.none") })]));

  const enabled = platforms.filter((p) => p.enabled).length;
  $("w-summary").replaceChildren(...[
    t(ingest.publishing ? "wizard.videoYes" : "wizard.videoNo"),
    fill("wizard.sumPlatforms", { count: enabled }),
    fill("wizard.sumDelay", { delay: seconds(settings.defaultDelaySeconds), protection: seconds(settings.protectionDelaySeconds) }),
    t(outputsRunning ? "wizard.onAir" : outputsHeld && ingest.publishing ? "wizard.stillHeld" : settings.autoStartOutputs ? "wizard.sumAuto" : "wizard.sumManual"),
  ].map((value) => element("li", { textContent: value })));
}

async function saveDelayStep() {
  const form = $("w-delay-form");
  if (!form.reportValidity()) return false;
  try {
    wizardBase = (await request("PUT", "settings", {
      defaultDelaySeconds: Number($("w-default").value),
      protectionDelaySeconds: Number($("w-protection").value),
    }, wizardBase)).revision;
    wizardScreen = await request("PUT", "transition", { ...wizardScreen, text: $("w-text").value }, wizardScreen.revision);
    await loadPreferences();
    return true;
  } catch (error) {
    toast(error.message);
    // show the current values; applying them is for the user to ask again
    if (error.stale) await fillWizard();
    return false;
  }
}

// savePreference changes one choice made here, from values just read.
async function savePreference(change) {
  await loadPreferences();
  const before = settings.revision;
  const saved = await request("PUT", "settings", { interface: { ...settings.interface, ...change } }, before);
  // the delays are not part of it: their fields are as current as before
  if (wizardBase === before) wizardBase = saved.revision;
  await loadPreferences();
  showStep();
}

// closing, by finishing or skipping, records it and lets the destinations work
// again when that cannot start a broadcast by itself
async function closeWizard() {
  try {
    await savePreference({ setupDone: true });
    await request("POST", "outputs/hold", { hold: false });
  } catch {
    // still held because OBS is sending video: the banner says so
  }
  await refresh();
}

$("w-next").onclick = async () => {
  if (STEPS[step] === "delay" && !(await saveDelayStep())) return;
  if (step === STEPS.length - 1) return $("wizard").close();
  step++;
  showStep();
};
$("w-back").onclick = () => {
  step--;
  showStep();
};
$("wizard").querySelector("[data-wizard=skip]").onclick = () => $("wizard").close();
$("wizard").addEventListener("close", closeWizard);
// an untouched default screen text follows the language
$("w-language").onchange = async () => {
  const untouched = $("w-text").value === t("wizard.defaultScreenText");
  await savePreference({ language: $("w-language").value });
  if (untouched) $("w-text").value = t("wizard.defaultScreenText");
};
$("w-theme").onchange = () => savePreference({ theme: $("w-theme").value });
$("w-copy").onclick = () => copyText($("w-server").textContent);
$("w-add-platform").onclick = () => openPlatform(null);
for (const opener of document.querySelectorAll("[data-wizard-open]")) opener.onclick = openWizard;
