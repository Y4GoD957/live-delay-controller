"use strict";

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
  toast(t("saved"));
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

PAGES.settings = { load: loadSettings };
PAGES.logs = { load: loadLogs };
PAGES.about = { load: loadAbout };
