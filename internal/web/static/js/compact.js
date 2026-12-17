"use strict";

// Compact mode: the essentials in a small window. The native window offers two
// functions; in a plain browser only the layout changes.

let pinned = null; // unknown until the window says what was remembered

async function readPin() {
  if (pinned === null) pinned = (await window.ldcWindowState()).onTop;
}

// applyWindow tells the native window which mode and theme are showing.
async function applyWindow() {
  // before the first page is shown there is nothing to tell
  if (!window.ldcWindow || !currentPage) return;
  await readPin();
  $("pin").hidden = false; // the native window can stay on top in any mode
  showPin();
  await window.ldcWindow(currentPage === "compact", pinned, document.documentElement.dataset.theme !== "light");
}

PAGES.compact = {
  async load() {
    if (!window.ldcWindowState) return;
    await readPin();
    $("c-pin").hidden = false;
    showPin();
  },
  render({ delay, platforms }) {
    const complete = delay.protection === "protected";
    badge("c-protection", complete ? "shield" : delay.protection === "disabled" ? "" : "warn",
      complete ? "shield-check" : delay.protection === "disabled" ? "shield-off" : "shield-alert",
      t("overview.protection") + ": " + t("protection." + delay.protection));
    const enabled = platforms.filter((p) => p.enabled).length;
    const connected = platforms.filter((p) => p.state === "connected").length;
    badge("c-destinations", connected < enabled ? "warn" : "", "radio-tower",
      fill("bar.destinations", { connected, enabled }));
  },
};

function showPin() {
  for (const id of ["pin", "c-pin"]) {
    $(id).setAttribute("aria-pressed", String(pinned));
    setIcon($(id).firstElementChild, pinned ? "pin" : "pin-off");
  }
}

$("c-pin").onclick = $("pin").onclick = () => {
  pinned = !pinned;
  showPin();
  applyWindow();
};
$("compact").onclick = () => showPage("compact");
$("c-expand").onclick = () => showPage(sessionStorage.getItem("fullPage") || "overview");

// The engine can ask this window to change page, enter or leave compact mode or
// pin itself (a shortcut, a control surface). Each command is carried out once
// and acknowledged, so the sender knows whether it really happened.
let lastWindowCommand = 0;

async function followWindowCommand(st) {
  const command = st && st.windowCommand;
  if (!command || command.id <= lastWindowCommand) return;
  lastWindowCommand = command.id;
  if (command.action === "navigate" && command.page === "alerts") {
    $("alerts-panel").showPopover();
  } else if (command.action === "navigate" && command.page === "integrations") {
    showPage("settings");
    $("integrations-card").scrollIntoView();
  } else if (command.action === "navigate" && (PAGES[command.page] || document.querySelector(`.page[data-name="${command.page}"]`))) {
    showPage(command.page);
  } else if (command.action === "compact") {
    const compact = command.mode === "toggle" ? currentPage !== "compact" : command.mode === "on";
    showPage(compact ? "compact" : sessionStorage.getItem("fullPage") || "overview");
    await applyWindow(); // acknowledged only once the window has changed
  } else if (command.action === "hide" && window.ldcHide) {
    // acknowledged first: the page goes away with the window
    await request("POST", "window/ack", { id: command.id });
    window.ldcHide();
    return;
  } else if (command.action === "onTop") {
    await readPin();
    pinned = command.mode === "toggle" ? !pinned : command.mode === "on";
    showPin();
    await applyWindow();
  } else {
    return; // not understood: leave it unacknowledged so the sender learns that
  }
  await request("POST", "window/ack", { id: command.id });
}
