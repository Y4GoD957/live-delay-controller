"use strict";

// Compact mode: the essentials in a small window. The native window offers two
// functions; in a plain browser only the layout changes.

let pinned = false;

// applyWindow tells the native window which mode and theme are showing.
function applyWindow() {
  if (!window.ldcWindow) return;
  window.ldcWindow(currentPage === "compact", pinned, document.documentElement.dataset.theme !== "light");
}

PAGES.compact = {
  async load() {
    if (!window.ldcWindowState) return;
    pinned = (await window.ldcWindowState()).onTop;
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
  $("c-pin").setAttribute("aria-pressed", String(pinned));
  setIcon($("c-pin").firstElementChild, pinned ? "pin" : "pin-off");
}

$("c-pin").onclick = () => {
  pinned = !pinned;
  showPin();
  applyWindow();
};
$("compact").onclick = () => showPage("compact");
$("c-expand").onclick = () => showPage(sessionStorage.getItem("fullPage") || "overview");
