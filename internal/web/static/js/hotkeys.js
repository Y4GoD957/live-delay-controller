"use strict";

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
    toast(t("saved"));
    await loadHotkeys();
  }
});

PAGES.hotkeys = { load: loadHotkeys };
