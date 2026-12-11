"use strict";

// The log page. The engine never records keys or tokens; redact() is a second
// barrier for anything copied or exported out of the application.

let entries = [];
let clearedAt = 0;
let loadedAt = 0;
const selected = new Set();

function redact(value) {
  return value
    .replace(/\b(token|stream_?key|key|password|secret|authorization)=\S+/gi, "$1=[redacted]")
    .replace(/(rtmps?:\/\/[^\/\s]+\/[^\/\s?]+)[\/?][^\s"]+/gi, "$1/[redacted]");
}

const entryID = (e) => e.time + e.message + (e.details || "");
const line = (e) => redact([e.time, e.level, e.message, e.details].filter(Boolean).join(" "));

function visibleEntries() {
  const search = $("log-search").value.trim().toLowerCase();
  const level = $("log-level").value;
  const category = $("log-category").value;
  return entries.filter((e) =>
    new Date(e.time).getTime() > clearedAt &&
    (level === "all" || (level === "problems" ? e.level === "WARN" || e.level === "ERROR" : e.level === level)) &&
    (category === "all" || categoryOf(e) === category) &&
    (!search || (eventTitle(e) + " " + e.message + " " + (e.details || "")).toLowerCase().includes(search)));
}

function logRow(e) {
  const problem = e.level === "WARN" || e.level === "ERROR";
  const level = element("span", {});
  badge(level, e.level === "ERROR" ? "bad" : e.level === "WARN" ? "warn" : "",
    e.level === "ERROR" ? "circle-x" : e.level === "WARN" ? "triangle-alert" : "info", t("level." + e.level));
  level.className = "badge";
  const advice = problem ? adviceFor(e.message + " " + (e.details || "")) : "";
  const row = element("li", { tabIndex: 0 },
    element("time", { textContent: new Date(e.time).toLocaleTimeString(language) }),
    element("span", {}, level),
    element("span", {},
      element("span", { textContent: eventTitle(e) }),
      advice && element("span", { className: "tip small", textContent: advice }),
      element("span", { className: "detail", textContent: redact(e.message + (e.details ? " " + e.details : "")) })));
  row.setAttribute("role", "option");
  row.setAttribute("aria-selected", String(selected.has(entryID(e))));
  const toggle = () => {
    if (!selected.delete(entryID(e))) selected.add(entryID(e));
    row.setAttribute("aria-selected", String(selected.has(entryID(e))));
  };
  row.onclick = toggle;
  row.onkeydown = (event) => {
    if (event.key !== "Enter" && event.key !== " ") return;
    event.preventDefault();
    toggle();
  };
  return row;
}

let logsShown = "";

function showLogs() {
  const visible = visibleEntries();
  const key = language + visible.map(entryID).join();
  if (key === logsShown) return;
  logsShown = key;
  $("log-rows").replaceChildren(...visible.map(logRow));
  $("log-empty").hidden = visible.length > 0;
  if ($("log-follow").checked) $("log-rows").scrollTop = $("log-rows").scrollHeight;
}

async function loadLogs() {
  loadedAt = Date.now();
  entries = await request("GET", "logs");
  showLogs();
}

PAGES.logs = {
  load: loadLogs,
  render() {
    if (Date.now() - loadedAt > 2000) loadLogs().catch(() => {});
  },
};

// the lines a copy or export takes: the selection, or everything visible
function chosenLines() {
  const visible = visibleEntries();
  const picked = visible.filter((e) => selected.has(entryID(e)));
  return (picked.length ? picked : visible).map(line).join("\n");
}

for (const id of ["log-search", "log-level", "log-category", "log-follow"]) $(id).addEventListener("input", showLogs);
$("log-copy").onclick = () => copyText(chosenLines());
$("log-export").onclick = () => {
  const url = URL.createObjectURL(new Blob([chosenLines() + "\n"], { type: "text/plain" }));
  element("a", { href: url, download: "live-delay-controller-" + new Date().toISOString().slice(0, 10) + ".log" }).click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
};
$("log-clear").onclick = () => {
  clearedAt = Date.now();
  selected.clear();
  showLogs();
};
