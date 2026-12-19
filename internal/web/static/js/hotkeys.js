"use strict";

const KEY_NAMES = { PageUp: "PageUp", PageDown: "PageDown", End: "End", Home: "Home", Insert: "Insert", Delete: "Delete", Pause: "Pause" };
// The actions a shortcut can run come from the engine's command catalog
// (GET /api/commands); there is no list here to fall out of date. Without the
// catalog the saved shortcuts are shown but cannot be edited.
let hotkeyCatalog = null; // stored action -> { command, risk, seconds, max }

function catalogActions(body) {
  const actions = {};
  for (const command of body.commands || []) {
    const seconds = (command.params || []).find((param) => param.kind === "seconds");
    for (const shortcut of command.shortcuts || []) {
      actions[shortcut.action] = { command: command.id, risk: command.risk, preset: !!shortcut.preset,
        seconds: !!shortcut.seconds, max: seconds && seconds.max ? seconds.max : 0 };
    }
  }
  return actions;
}

// risky: the action can remove protection, so it needs the user's confirmation
const risky = (action) => !!hotkeyCatalog && !!hotkeyCatalog[action] && hotkeyCatalog[action].risk === "protection";
const timed = (action) => !!hotkeyCatalog && !!hotkeyCatalog[action] && hotkeyCatalog[action].seconds;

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

function keycaps(combo) {
  return combo ? combo.split("+").map((key) => element("kbd", { textContent: key })) : [element("span", { className: "muted", textContent: t("hotkey.press") })];
}

// markConflicts flags shortcuts that use the same keys.
function markConflicts() {
  const rows = [...$("hotkey-rows").children].map((row) => ({ row, value: row.read() }));
  let conflicts = 0;
  for (const { row, value } of rows) {
    const clash = !value.disabled && value.keys !== "" &&
      rows.some((other) => other.row !== row && !other.value.disabled && other.value.keys === value.keys);
    row.querySelector(".keys").classList.toggle("danger", clash);
    if (clash) conflicts++;
  }
  $("hotkey-conflict").hidden = conflicts === 0;
  $("hotkey-save").disabled = conflicts > 0;
  // a key alone is taken from every other program, games included
  $("hotkey-bare").hidden = !rows.some(({ value }) =>
    !value.disabled && value.scope !== "app" && value.keys !== "" && !value.keys.includes("+"));
  $("hotkey-empty").hidden = rows.length > 0;
}

function hotkeyRow(hotkey) {
  let combo = hotkey.keys || "";
  const keys = element("button", { type: "button", className: "keys", title: t("hotkey.change") }, ...keycaps(combo));
  const describeKeys = () => keys.setAttribute("aria-label", t("hotkey.keys") + ": " + (combo || t("hotkey.press")));
  describeKeys();
  // while this field records, the global shortcuts must not act
  let renew;
  const choose = (pressed) => {
    combo = pressed;
    keys.replaceChildren(...keycaps(combo));
    describeKeys();
    markConflicts();
  };
  // a shortcut already registered never reaches this field as a key press: the
  // engine receives it and hands it back here
  const capturing = (on) => request("PUT", "hotkeys/capture", { capturing: on })
    .then((reply) => on && reply && reply.pressed && document.activeElement === keys && choose(reply.pressed))
    .catch(() => {});
  keys.addEventListener("focus", () => {
    capturing(true);
    renew = setInterval(() => (keys.isConnected ? capturing(true) : clearInterval(renew)), 300);
  });
  keys.addEventListener("blur", () => {
    clearInterval(renew);
    capturing(false);
  });
  // press the combination with the field focused; Tab and Escape keep working
  keys.addEventListener("keydown", (event) => {
    if (event.key === "Tab" || event.key === "Escape") return;
    event.preventDefault();
    const pressed = comboOf(event);
    if (pressed) choose(pressed);
  });
  const names = hotkeyCatalog ? Object.keys(hotkeyCatalog) : [];
  const stored = hotkey.action || "toggle";
  // a saved action the catalog no longer offers stays visible, marked unavailable
  const offered = names.includes(stored) || !hotkey.action || !hotkeyCatalog ? names : [stored, ...names];
  const action = element("select", {}, ...(hotkeyCatalog ? offered : [stored]).map((value) =>
    element("option", { value, textContent: t("action.name." + value) + (hotkeyCatalog && !names.includes(value) ? " (" + t("hotkey.unavailable") + ")" : "") })));
  action.value = stored;
  action.disabled = !hotkeyCatalog;
  action.setAttribute("aria-label", t("hotkey.action"));
  const time = element("input", { type: "number", min: 0, value: hotkey.seconds || "", placeholder: t("hotkey.default"), title: t("hotkey.secondsHelp") });
  time.setAttribute("aria-label", t("hotkey.seconds"));
  time.disabled = !hotkeyCatalog;
  const presets = (settings && settings.presetList) || [];
  const label = (p) => (p.name ? p.name + " (" + p.seconds + " s)" : p.seconds + " s");
  const preset = element("select", {}, ...presets.map((p) => element("option", { value: p.id, textContent: label(p) })));
  if (hotkey.preset && !presets.some((p) => p.id === hotkey.preset)) {
    preset.append(element("option", { value: hotkey.preset, textContent: t("hotkey.presetGone") }));
  }
  if (hotkey.preset) preset.value = hotkey.preset;
  preset.setAttribute("aria-label", t("hotkey.preset"));
  preset.disabled = !hotkeyCatalog;
  const scope = element("select", { title: t("hotkey.scopeHelp") },
    ...["global", "app"].map((value) => element("option", { value, textContent: t("hotkey.scope." + value) })));
  scope.value = hotkey.scope || "global";
  scope.setAttribute("aria-label", t("hotkey.scope"));
  scope.disabled = !hotkeyCatalog;
  const active = element("input", { type: "checkbox", checked: !hotkey.disabled, onchange: () => markConflicts() });
  const confirmed = element("input", { type: "checkbox", checked: !!hotkey.confirmed });
  const confirmLabel = element("label", { className: "check confirm", title: t("hotkey.risky") }, confirmed, element("span", { textContent: t("hotkey.confirm") }));
  const describe = () => {
    const info = hotkeyCatalog && hotkeyCatalog[action.value];
    time.hidden = !timed(action.value);
    preset.hidden = !(info && info.preset);
    if (info && info.max) time.max = info.max;
    confirmLabel.hidden = !risky(action.value);
    action.title = t("action.desc." + action.value) + (risky(action.value) ? " — " + t("hotkey.risky") : "");
  };
  // a confirmation given for one action does not carry over to another
  action.addEventListener("change", () => {
    confirmed.checked = false;
    describe();
  });
  describe();
  confirmed.disabled = !hotkeyCatalog;
  active.disabled = !hotkeyCatalog;
  const remove = element("button", { type: "button", className: "icon-only", title: t("platform.remove") }, icon("trash-2"));
  remove.disabled = !hotkeyCatalog;
  keys.disabled = !hotkeyCatalog;
  remove.setAttribute("aria-label", t("platform.remove"));
  const row = element("div", { className: "hotkey" }, action, keys, element("span", { className: "param" }, time, preset), scope,
    element("label", { className: "check" }, active, element("span", { textContent: t("hotkey.active") })), confirmLabel, remove);
  remove.onclick = () => {
    row.remove();
    markConflicts();
  };
  row.read = () => ({ scope: scope.value === "app" ? "app" : "", preset: !preset.hidden ? preset.value : "", keys: combo, action: action.value, seconds: timed(action.value) ? Number(time.value) : Number(hotkey.seconds || 0), disabled: !active.checked,
    confirmed: risky(action.value) ? confirmed.checked : !hotkeyCatalog && !!hotkey.confirmed });
  return row;
}

function showHotkeys(list) {
  $("hotkey-rows").replaceChildren(...list.map(hotkeyRow));
  markConflicts();
}

async function showHotkeyProblems() {
  const problems = await request("GET", "hotkeys/problems");
  $("hotkey-problems").hidden = problems.length === 0;
  $("hotkey-problem-list").replaceChildren(...problems.map((value) => element("li", { textContent: value })));
}

let hotkeyTesting = false;

function showHotkeyTest(test) {
  hotkeyTesting = test.active;
  text($("hotkey-test").lastElementChild, t(test.active ? "hotkey.testStop" : "hotkey.testStart"));
  $("hotkey-test").setAttribute("aria-pressed", String(test.active));
  text("hotkey-test-left", test.active ? Math.ceil(test.remainingSeconds) + " s" : "");
  $("hotkey-presses").replaceChildren(...test.presses.slice().reverse().map((press) => element("li", {},
    element("span", { className: "muted", textContent: new Date(press.at).toLocaleTimeString(language) }),
    element("span", {}, ...keycaps(press.keys)),
    element("span", { textContent: [press.window, press.screen].filter(Boolean).join(" · ") }))));
}

$("hotkey-test").onclick = async () => showHotkeyTest(await request("PUT", "hotkeys/test", { enabled: !hotkeyTesting }));
setInterval(async () => {
  if (!hotkeyTesting) return;
  try {
    showHotkeyTest(await request("GET", "hotkeys/test"));
  } catch {
    // the banner reports an unreachable engine
  }
}, 1000);

let hotkeysBase; // the revision the rows were filled with

async function loadHotkeys() {
  showHotkeyTest(await request("GET", "hotkeys/test"));
  await loadPreferences();
  let failed = false;
  try {
    hotkeyCatalog = catalogActions(await request("GET", "commands"));
    failed = Object.keys(hotkeyCatalog).length === 0;
  } catch {
    hotkeyCatalog = null;
    failed = true;
  }
  if (failed) hotkeyCatalog = null;
  $("hotkey-catalog-error").hidden = !failed;
  for (const id of ["hotkey-add", "hotkey-defaults"]) $(id).disabled = failed;
  showProfiles();
  hotkeysBase = settings.revision;
  showHotkeys(settings.hotkeys);
  $("hotkey-save").disabled = failed || $("hotkey-save").disabled;
  await showHotkeyProblems();
}

$("hotkey-add").onclick = () => {
  $("hotkey-rows").append(hotkeyRow({}));
  markConflicts();
  $("hotkey-rows").lastElementChild.querySelector(".keys").focus();
};
$("hotkey-defaults").onclick = async () => {
  showHotkeys((await request("GET", "defaults")).settings.hotkeys);
  toast(t("transition.resetDone"));
};
$("hotkey-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!hotkeyCatalog) return;
  const hotkeys = [...$("hotkey-rows").children].map((row) => row.read());
  if (hotkeys.some((h) => h.keys === "")) return toast(t("hotkey.missing"));
  if (await act("PUT", "settings", { hotkeys }, hotkeysBase)) {
    toast(t("saved"));
    await loadHotkeys();
  }
});

// ---- profiles ----

// profileName is what a profile is called on screen. The built-in one follows
// the interface's language; a name the user chose is shown as typed.
const profileName = (p) => (p.id === "default" && p.name === "Default" && !p.named ? t("profile.default") : p.name);

function showProfiles() {
  $("profile-select").replaceChildren(...settings.hotkeyProfiles.map((p) => element("option", { value: p.id, textContent: profileName(p) })));
  $("profile-select").value = settings.activeHotkeyProfile;
  $("profile-delete").disabled = settings.hotkeyProfiles.length < 2;
}

// askName asks for a name; null when cancelled.
function askName(title, value = "") {
  const dialog = $("name-dialog");
  $("name-title").textContent = title;
  $("name-value").value = value;
  dialog.showModal();
  $("name-value").select();
  return new Promise((resolve) => {
    const done = (result) => {
      $("name-form").onsubmit = $("name-cancel").onclick = dialog.oncancel = null;
      dialog.close();
      resolve(result);
    };
    $("name-form").onsubmit = (event) => {
      event.preventDefault();
      const name = $("name-value").value.trim();
      if (name) done(name);
    };
    $("name-cancel").onclick = dialog.oncancel = () => done(null);
  });
}

async function changeProfile(body) {
  if (await act("POST", "hotkeys/profiles", body)) await loadHotkeys();
  else toast(actionError);
}

const activeProfile = () => settings.hotkeyProfiles.find((p) => p.id === settings.activeHotkeyProfile);

$("profile-select").onchange = () => changeProfile({ action: "activate", id: $("profile-select").value });
$("profile-new").onclick = async () => {
  const name = await askName(t("profile.new"));
  if (name) await changeProfile({ action: "create", name });
};
$("profile-rename").onclick = async () => {
  const shown = profileName(activeProfile());
  const name = await askName(t("profile.rename"), shown);
  if (name && name !== shown) await changeProfile({ action: "rename", id: activeProfile().id, name });
};
$("profile-duplicate").onclick = async () => {
  const name = await askName(t("profile.duplicate"), profileName(activeProfile()) + " 2");
  if (name) await changeProfile({ action: "duplicate", id: activeProfile().id, name });
};
$("profile-delete").onclick = async () => {
  const { id } = activeProfile();
  if (await confirmAction(fill("profile.deleteAsk", { name: profileName(activeProfile()) }), t("profile.delete"))) await changeProfile({ action: "delete", id });
};

// ---- application-only shortcuts ----

// They work while this window has focus, and never while the user is typing,
// recording a shortcut or answering a dialog.
document.addEventListener("keydown", (event) => {
  if (event.repeat || event.defaultPrevented || !settings || document.querySelector("dialog[open]")) return;
  const target = event.target;
  if (target.closest("input, textarea, select, .keys, [contenteditable]")) return;
  const keys = comboOf(event);
  if (!keys || !settings.hotkeys.some((h) => h.scope === "app" && !h.disabled && h.keys === keys)) return;
  event.preventDefault();
  act("POST", "hotkeys/run", { keys }).then((ok) => ok || (actionError && toast(actionError)));
});

PAGES.hotkeys = { load: loadHotkeys };
