"use strict";

// Starts the interface once every page has registered itself.

for (const host of document.querySelectorAll("[data-icon]")) host.replaceChildren(icon(host.dataset.icon));
for (const link of document.querySelectorAll("[data-open]")) link.onclick = () => showPage(link.dataset.open);
for (const item of document.querySelectorAll("#nav [data-page]")) item.onclick = () => showPage(item.dataset.page);

// The sidebar can be collapsed by hand; it collapses by itself in small windows.
const narrow = matchMedia("(max-width: 900px)");

function applySidebar() {
  const collapsed = narrow.matches || localStorage.getItem("sidebar") === "collapsed";
  $("shell").classList.toggle("collapsed", collapsed);
  $("collapse").setAttribute("aria-pressed", String(collapsed));
  $("collapse").disabled = narrow.matches;
  setIcon($("collapse").querySelector(".icon-host"), collapsed ? "panel-left-open" : "panel-left-close");
  // names stay available when only icons are shown
  for (const item of document.querySelectorAll("#nav button")) {
    item.title = collapsed ? item.textContent.trim() : "";
    item.setAttribute("aria-label", item.textContent.trim());
  }
}

$("collapse").onclick = () => {
  localStorage.setItem("sidebar", $("shell").classList.contains("collapsed") ? "" : "collapsed");
  applySidebar();
};
narrow.addEventListener("change", applySidebar);

async function start() {
  translate();
  await refresh();
  applySidebar();
  if (new URLSearchParams(location.search).has("popout")) {
    document.body.classList.add("popout");
    showPage("chat");
  } else showPage(sessionStorage.getItem("page") || "overview");
  try {
    text("top-version", (await request("GET", "about")).version || "");
  } catch {
    // the banner already says the engine is unreachable
  }
  loop();
  // only on a new installation: someone with destinations is already set up
  if (status && !settings.interface.setupDone && status.platforms.length === 0 && currentPage !== "compact") {
    openWizard().catch((error) => toast(error.message));
  }
}

start();
