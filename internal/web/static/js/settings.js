"use strict";

// ---- theme ----

const systemDark = matchMedia("(prefers-color-scheme: dark)");

function applyTheme(theme) {
  // a user theme decides between dark and light by its base
  const custom = settings && settings.themes && settings.themes.find((x) => x.id === settings.activeTheme);
  if (custom) theme = custom.base;
  const resolved = theme === "system" ? (systemDark.matches ? "dark" : "light") : theme || "dark";
  if (document.documentElement.dataset.theme === resolved) return;
  document.documentElement.dataset.theme = resolved;
  applyWindow();
}

systemDark.addEventListener("change", () => settings && applyTheme(settings.interface.theme));

// ---- settings ----

// form field -> setting, by kind
const CHECKS = {
  "s-minimized": "startMinimized", "s-minimize-tray": "minimizeToTray", "s-close-tray": "closeToTray",
  "s-notifications": "notifications", "s-notify-delay": "notifyDelay", "s-notify-connections": "notifyConnections",
  "s-sounds": "hotkeySounds",
};
const NUMBERS = {
  "s-default": "defaultDelaySeconds", "s-protection": "protectionDelaySeconds", "s-maxdelay": "maxDelaySeconds",
  "s-maxmemory": "maxBufferMB", "s-retry-initial": "retryInitialSeconds", "s-retry-max": "retryMaxSeconds",
  "s-retry-attempts": "retryMaxAttempts",
};

function showSettings(values) {
  $("s-language").value = values.interface.language;
  $("s-theme").value = values.interface.theme;
  for (const [id, name] of Object.entries(CHECKS)) $(id).checked = values.interface[name];
  for (const [id, name] of Object.entries(NUMBERS)) $(id).value = values[name];
  $("s-presets").value = values.presets.join(", ");
  $("s-autooutputs").checked = values.autoStartOutputs;
  $("s-vertical").checked = values.vertical.enabled;
  $("s-vertical-address").value = values.vertical.address;
  $("s-loglevel").value = values.logLevel;
}

const parsePresets = (value) => value.split(",").map((v) => v.trim()).filter(Boolean).map(Number);

function settingsBody() {
  const body = {
    interface: { ...settings.interface, language: $("s-language").value, theme: $("s-theme").value },
    presets: parsePresets($("s-presets").value).sort((a, b) => a - b),
    autoStartOutputs: $("s-autooutputs").checked,
    vertical: { enabled: $("s-vertical").checked, address: $("s-vertical-address").value.trim() },
    logLevel: $("s-loglevel").value,
  };
  for (const [id, name] of Object.entries(CHECKS)) body.interface[name] = $(id).checked;
  for (const [id, name] of Object.entries(NUMBERS)) body[name] = Number($(id).value);
  // choosing a built-in appearance here leaves the user's theme
  if (body.interface.theme !== settings.interface.theme) Object.assign(body, { themes: settings.themes, activeTheme: "" });
  return body;
}

function setDirty(dirty) {
  $("s-dirty").hidden = !dirty;
  $("s-discard").disabled = !dirty;
}

let autostartEnabled = false;

async function loadSettings() {
  await loadPreferences();
  const autostart = await request("GET", "autostart");
  autostartEnabled = autostart.enabled;
  $("s-autostart-row").hidden = !autostart.supported;
  $("s-autostart").checked = autostart.enabled;
  showSettings(settings);
  $("s-error").hidden = true;
  setDirty(false);
}

$("settings-form").addEventListener("input", () => setDirty(true));

$("settings-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const presets = parsePresets($("s-presets").value);
  if (!presets.length || presets.length > 12 || presets.some((v) => !Number.isInteger(v) || v < 1)) {
    text("s-error", t("settings.badPresets"));
    $("s-error").hidden = false;
    return;
  }
  try {
    await request("PUT", "settings", settingsBody());
    const autostart = $("s-autostart").checked;
    if (!$("s-autostart-row").hidden && autostart !== autostartEnabled) {
      await request("PUT", "autostart", { enabled: autostart });
    }
    await loadSettings();
    toast(t("saved"));
  } catch (error) {
    text("s-error", t("error.command") + " " + error.message);
    $("s-error").hidden = false;
  }
});

$("s-discard").onclick = () => loadSettings().catch((error) => toast(error.message));

$("s-defaults").onclick = async () => {
  const defaults = (await request("GET", "defaults")).settings;
  // the language and what the assistant recorded are not preferences to reset
  defaults.interface = { ...defaults.interface, language: $("s-language").value, setupDone: settings.interface.setupDone };
  showSettings(defaults);
  setDirty(true);
  toast(t("transition.resetDone"));
};

// the second input as the engine has it now, which a restart may still change
function showVertical() {
  const vertical = status && status.vertical;
  $("vertical-state").hidden = !vertical;
  if (!vertical) return;
  text("vertical-state", fill(vertical.publishing ? "vertical.receiving" : "vertical.waiting", { server: vertical.server }));
  $("vertical-state").dataset.tone = vertical.publishing ? "good" : "info";
}

setInterval(() => {
  if (currentPage === "settings") showVertical();
}, 1000);

PAGES.settings = {
  // coming back to the page keeps what was not saved yet
  async load() {
    if ($("s-dirty").hidden) await loadSettings();
    if (typeof loadIntegrations === "function") await loadIntegrations();
    await loadStreamerbot();
    await loadStreamDeck();
    showVertical();
  },
};

// ---- about ----

async function loadVersion() {
  text("version", (await request("GET", "about")).version || "–");
}

// ---- backup ----

function backupResult(message, tone) {
  text("backup-result", message);
  $("backup-result").dataset.tone = tone;
  $("backup-result").hidden = false;
}

$("backup-export").onclick = async () => {
  try {
    const data = JSON.stringify(await request("GET", "backup"), null, 2);
    const url = URL.createObjectURL(new Blob([data + "\n"], { type: "application/json" }));
    element("a", { href: url, download: "live-delay-controller-settings-" + new Date().toISOString().slice(0, 10) + ".json" }).click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    backupResult(t("backup.exported"), "info");
  } catch (error) {
    backupResult(error.message, "bad");
  }
};

$("backup-import").onclick = () => $("backup-file").click();

$("backup-file").onchange = async () => {
  const [file] = $("backup-file").files;
  $("backup-file").value = ""; // choosing the same file again must work
  if (!file) return;
  let backup;
  try {
    if (file.size > 200000) throw new Error();
    backup = JSON.parse(await file.text());
  } catch {
    backupResult(t("backup.invalid"), "bad");
    return;
  }
  if (!(await confirmAction(fill("backup.confirm", { file: file.name }), t("backup.import")))) return;
  try {
    const { needKey } = await request("POST", "backup", backup);
    await loadSettings();
    backupResult(needKey.length ? fill("backup.needKey", { names: needKey.join(", ") }) : t("backup.imported"), needKey.length ? "warn" : "info");
  } catch (error) {
    backupResult(error.message === "busy" ? t("backup.busy") : t("backup.refused") + " " + error.message, "bad");
  }
};
