"use strict";

// Warnings and errors, reachable from every page. A problem counts as new until
// the list is opened; one that keeps repeating does not count again unless it
// was quiet for a while.

const QUIET_MS = 120000;
let problems = []; // newest first, one per distinct title
let alertsAt = 0;

const seenAlerts = () => JSON.parse(sessionStorage.getItem("alerts") || "{}");

function unseenAlerts() {
  const seen = seenAlerts();
  let changed = false;
  const unseen = problems.filter((p) => {
    const last = seen[p.title];
    if (last === undefined || p.at - last > QUIET_MS) return true;
    if (p.at > last) {
      seen[p.title] = p.at; // still the same ongoing problem
      changed = true;
    }
    return false;
  });
  if (changed) sessionStorage.setItem("alerts", JSON.stringify(seen));
  return unseen.length;
}

function showAlertCount() {
  const button = $("alerts");
  const unseen = unseenAlerts();
  button.hidden = problems.length === 0;
  text("alerts-count", unseen ? String(unseen) : "");
  button.classList.toggle("tone-warn", unseen > 0);
  const label = unseen ? fill("alerts.new", { count: unseen }) : t("alerts.title");
  button.setAttribute("aria-label", label);
  button.title = label;
}

async function checkAlerts() {
  if (Date.now() - alertsAt < 3000) return;
  alertsAt = Date.now();
  const byTitle = new Map();
  for (const entry of await request("GET", "logs")) {
    if (entry.level !== "WARN" && entry.level !== "ERROR") continue;
    const title = eventTitle(entry);
    const times = (byTitle.get(title) || { times: 0 }).times + 1;
    byTitle.set(title, { title, times, at: new Date(entry.time).getTime(), entry });
  }
  problems = [...byTitle.values()].sort((a, b) => b.at - a.at);
  showAlertCount();
}

function listAlerts() {
  $("alerts-list").replaceChildren(...problems.slice(0, 6).map((p) => {
    const advice = adviceFor(p.entry.message + " " + (p.entry.details || ""));
    return element("li", {},
      element("strong", { textContent: p.title }),
      element("span", { className: "muted small", textContent: new Date(p.at).toLocaleTimeString(language) + (p.times > 1 ? " · " + fill("alerts.times", { count: p.times }) : "") }),
      advice && element("span", { className: "small", textContent: advice }));
  }));
}

$("alerts-panel").addEventListener("toggle", (event) => {
  if (event.newState !== "open") return;
  listAlerts();
  sessionStorage.setItem("alerts", JSON.stringify(Object.fromEntries(problems.map((p) => [p.title, p.at]))));
  showAlertCount();
});
$("alerts-all").onclick = () => {
  $("alerts-panel").hidePopover();
  showPage("logs");
};
