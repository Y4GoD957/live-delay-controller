"use strict";

const KEY_NAMES = { PageUp: "PageUp", PageDown: "PageDown", End: "End", Home: "Home", Insert: "Insert", Delete: "Delete", Pause: "Pause" };
const HOTKEY_ACTIONS = ["enable", "disable", "toggle", "protect", "protectOn", "protectOff", "increase", "decrease",
  "openWindow", "openSettings", "openDiagnostics", "toggleCompact", "toggleOnTop", "hideWindow", "toggleWindow"];
// actions that remove a guarantee: shown with a warning
const RISKY = ["protectOff"];
// actions that need the user's confirmation to be able to remove protection
const CONFIRMED = ["protect", "protectOff"];
// actions that take a number of seconds
const TIMED = ["enable", "protect", "protectOn"];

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
  $("hotkey-empty").hidden = rows.length > 0;
}

function hotkeyRow(hotkey) {
  let combo = hotkey.keys || "";
  const keys = element("button", { type: "button", className: "keys", title: t("hotkey.change") }, ...keycaps(combo));
  const describeKeys = () => keys.setAttribute("aria-label", t("hotkey.keys") + ": " + (combo || t("hotkey.press")));
  describeKeys();
  // press the combination with the field focused; Tab and Escape keep working
  keys.addEventListener("keydown", (event) => {
    if (event.key === "Tab" || event.key === "Escape") return;
    event.preventDefault();
    const pressed = comboOf(event);
    if (!pressed) return;
    combo = pressed;
    keys.replaceChildren(...keycaps(combo));
    describeKeys();
    markConflicts();
  });
  const action = element("select", {}, ...HOTKEY_ACTIONS.map((value) =>
    element("option", { value, textContent: t("action.name." + value) })));
  action.value = hotkey.action || "toggle";
  action.setAttribute("aria-label", t("hotkey.action"));
  const time = element("input", { type: "number", min: 0, value: hotkey.seconds || "", placeholder: t("hotkey.default"), title: t("hotkey.secondsHelp") });
  time.setAttribute("aria-label", t("hotkey.seconds"));
  const timed = () => {
    time.style.visibility = TIMED.includes(action.value) ? "" : "hidden";
    action.title = RISKY.includes(action.value) ? t("hotkey.risky") : "";
  };
  action.addEventListener("change", timed);
  timed();
  const active = element("input", { type: "checkbox", checked: !hotkey.disabled, onchange: () => markConflicts() });
  const confirmed = element("input", { type: "checkbox", checked: !!hotkey.confirmed });
  const confirmLabel = element("label", { className: "check", title: t("hotkey.risky") }, confirmed, element("span", { textContent: t("hotkey.confirm") }));
  const showConfirm = () => (confirmLabel.hidden = !CONFIRMED.includes(action.value));
  action.addEventListener("change", showConfirm);
  showConfirm();
  const remove = element("button", { type: "button", className: "icon-only", title: t("platform.remove") }, icon("trash-2"));
  remove.setAttribute("aria-label", t("platform.remove"));
  const row = element("div", { className: "hotkey" }, action, keys, time,
    element("label", { className: "check" }, active, element("span", { textContent: t("hotkey.active") })), confirmLabel, remove);
  remove.onclick = () => {
    row.remove();
    markConflicts();
  };
  row.read = () => ({ keys: combo, action: action.value, seconds: TIMED.includes(action.value) ? Number(time.value) : 0, disabled: !active.checked,
    confirmed: CONFIRMED.includes(action.value) && confirmed.checked });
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

async function loadHotkeys() {
  showHotkeyTest(await request("GET", "hotkeys/test"));
  await loadPreferences();
  showHotkeys(settings.hotkeys);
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
  const hotkeys = [...$("hotkey-rows").children].map((row) => row.read());
  if (hotkeys.some((h) => h.keys === "")) return toast(t("hotkey.missing"));
  if (await act("PUT", "settings", { hotkeys })) {
    toast(t("saved"));
    await loadHotkeys();
  }
});

PAGES.hotkeys = { load: loadHotkeys };
