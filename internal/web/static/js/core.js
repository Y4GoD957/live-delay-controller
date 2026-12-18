"use strict";

// Shared plumbing: the API client, helpers, pages and the status loop.

const $ = (id) => document.getElementById(id);

// The token arrives in the URL fragment, which is never sent to a server.
const fragment = new URLSearchParams(location.hash.slice(1));
if (fragment.has("token")) sessionStorage.setItem("token", fragment.get("token"));
if (fragment.has("page")) sessionStorage.setItem("page", fragment.get("page"));
if (location.hash) history.replaceState(null, "", location.pathname + location.search);

let status = null;
let settings = null;
let actionError = "";

// PAGES maps a page name to { load, render }: load runs when the page is opened,
// render on every status update while it is visible.
const PAGES = {};

// ---- API ----

// The revisions of the settings this window itself produced, each keyed by the
// one before it, and the writes still waiting for their answer.
const ownRevisions = new Map();
let writing = 0;

// What can be edited and saved back comes with a revision, kept on the object as
// "revision". A form remembers the one it was filled with and names it when
// saving; the engine refuses the write if the values changed since.
async function request(method, path, body, base) {
  const write = method !== "GET";
  const headers = { Authorization: "Bearer " + (sessionStorage.getItem("token") || "") };
  if (base !== undefined) headers["If-Match"] = base;
  if (write) writing++;
  let response;
  try {
    response = await fetch("/api/" + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const before = response.headers.get("X-Settings-Before");
    const after = response.headers.get("X-Settings-After");
    if (before !== after) ownRevisions.set(before, after);
  } finally {
    if (write) writing--;
  }
  if (response.status === 412 || response.status === 428) {
    // nothing was saved, and nothing is sent again on its own
    $("conflict").hidden = false;
    $("conflict").scrollIntoView({ block: "nearest" });
    throw Object.assign(new Error(t("conflict.message")), { stale: true });
  }
  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(data.error || response.statusText);
  }
  if (response.status === 204) return null;
  if (base !== undefined) $("conflict").hidden = true;
  if (response.headers.get("Content-Type") === "image/png") return response.blob();
  const data = await response.json();
  const revision = response.headers.get("ETag");
  // not enumerable: it is not sent back as part of the values
  if (revision && data) Object.defineProperty(data, "revision", { value: revision });
  return data;
}

// pending holds the commands in flight, so that repeated clicks or key repeats
// never send the same command twice.
const pending = new Set();

// act runs a command and refreshes. It returns false when the command failed or
// was already running.
let formTouched = false; // the page holds edits that were not saved
document.addEventListener("input", (event) => {
  if (event.target.closest("#main")) formTouched = true;
});

async function act(method, path, body, base) {
  const command = method + " " + path;
  if (pending.has(command)) return false;
  pending.add(command);
  const source = document.activeElement instanceof HTMLButtonElement ? document.activeElement : null;
  if (source) source.dataset.busy = "";
  // a command from outside the page, such as from the top bar, saves nothing
  // typed in it
  const fromPage = document.activeElement?.closest("#main");
  try {
    const result = await request(method, path, body, base);
    actionError = "";
    if (method !== "GET" && fromPage) formTouched = false;
    return result === null ? true : result;
  } catch (error) {
    actionError = error.message;
    return false;
  } finally {
    await refresh();
    pending.delete(command);
    if (source) delete source.dataset.busy;
  }
}

// ---- helpers ----

const seconds = (value) => (value < 10 && value % 1 ? value.toFixed(1) : Math.round(value)) + " s";
const bitrate = (bps) => (bps ? (bps / 1e6).toFixed(2) + " Mbps" : "–");
const megabytes = (bytes) => Math.round(bytes / 1048576) + " MB";

function duration(total) {
  if (!total) return "–";
  const pad = (n) => String(Math.floor(n)).padStart(2, "0");
  return pad(total / 3600) + ":" + pad((total / 60) % 60) + ":" + pad(total % 60);
}

// fill replaces {name} in a translated message.
// a count of one takes the singular form of the text, where there is one
const fill = (key, values) => t(Number(values.count) === 1 && MESSAGES[key + ".one"] ? key + ".one" : key).replace(/\{(\w+)\}/g, (match, name) => values[name] ?? match);

function element(tag, properties = {}, ...children) {
  const node = Object.assign(document.createElement(tag), properties);
  node.append(...children.filter((child) => child !== null && child !== undefined && child !== false));
  return node;
}

// button builds a button with an optional icon and a translated label.
function button(label, iconName, onclick, className = "") {
  return element("button", { type: "button", className, onclick },
    iconName && icon(iconName), element("span", { textContent: label }));
}

// text changes content only when needed, so live regions and selections are not
// disturbed by the status loop.
function text(node, value) {
  if (typeof node === "string") node = $(node);
  if (node.textContent !== value) node.textContent = value;
}

// badge shows a state as icon, words and color.
function badge(node, tone, iconName, label) {
  if (typeof node === "string") node = $(node);
  const key = [tone, iconName, label].join("|");
  if (node.dataset.shown === key) return;
  node.dataset.shown = key;
  node.dataset.tone = tone;
  node.replaceChildren(icon(iconName), element("span", { textContent: label }));
}

function toast(message) {
  $("toast").textContent = message;
  $("toast").hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => ($("toast").hidden = true), 5000);
}

async function copyText(value) {
  try {
    await navigator.clipboard.writeText(value);
    toast(t("copied"));
  } catch {
    toast(t("copyFailed"));
  }
}

// One question at a time. It is answered by the button or key itself, not by
// the dialog's close event: that one arrives later and could hand the answer of
// a new question to an old one.
let answer = null;

function settle(value) {
  const resolve = answer;
  answer = null;
  if (resolve) resolve(value);
}

$("confirm-dialog").querySelector("form").addEventListener("submit", (event) => settle(event.submitter.value === "yes"));
$("confirm-dialog").addEventListener("cancel", () => settle(false));

// confirmAction asks before something that cannot be undone. Cancel has the
// focus, so Enter does not confirm by accident.
function confirmAction(message, label = t("action.confirm")) {
  const dialog = $("confirm-dialog");
  settle(false);
  if (dialog.open) dialog.close();
  $("confirm-text").textContent = message;
  $("confirm-yes").textContent = label;
  dialog.showModal();
  return new Promise((resolve) => (answer = resolve));
}

// ---- pages ----

let currentPage = "";

function showPage(name) {
  if (!document.querySelector(`.page[data-name="${name}"]`)) name = "overview";
  currentPage = name;
  formTouched = false;
  sessionStorage.setItem("page", name);
  for (const page of document.querySelectorAll(".page")) page.hidden = page.dataset.name !== name;
  for (const item of document.querySelectorAll("#nav [data-page]")) {
    if (item.dataset.page === name) item.setAttribute("aria-current", "page");
    else item.removeAttribute("aria-current");
  }
  $("page-title").textContent = t("nav." + name);
  $("main").scrollTop = 0;
  document.body.classList.toggle("compact", name === "compact");
  if (name !== "compact") sessionStorage.setItem("fullPage", name);
  applyWindow();
  const page = PAGES[name] || {};
  renderShared(status);
  if (status && page.render) page.render(status);
  if (page.load) page.load().catch((error) => toast(error.message));
}

// ---- shell: top bar, status bar and banner ----

function renderShell() {
  const { delay, ingest, obs, platforms, outputsRunning } = status;
  badge("top-video", ingest.publishing ? "good" : "", ingest.publishing ? "circle-check" : "circle",
    t(ingest.publishing ? "pill.obsReceiving" : "pill.obsWaiting"));
  const broadcasting = outputsRunning && platforms.some((p) => p.state === "connected");
  badge("top-broadcast", broadcasting ? "info" : "", broadcasting ? "radio" : "square",
    t(broadcasting ? "pill.broadcasting" : outputsRunning ? "pill.outputsOn" : "pill.outputsOff"));
  $("top-obs").hidden = !obs.enabled;
  badge("top-obs", obs.connected ? "good" : "warn", obs.connected ? "circle-check" : "loader-circle",
    obs.connected ? "WebSocket" : t("obs.connecting"));

  const connected = platforms.filter((p) => p.state === "connected").length;
  const enabled = platforms.filter((p) => p.enabled).length;
  barItem("bar-engine", "circle-check", t("bar.engine"));
  barItem("bar-obs", ingest.publishing ? "circle-check" : "circle", t(ingest.publishing ? "bar.video" : "bar.noVideo"));
  barItem("bar-destinations", "radio-tower", fill("bar.destinations", { connected, enabled }));
  barItem("bar-delay", "timer", fill("bar.delay", { delay: delay.covering ? "—" : seconds(delay.appliedSeconds) }));

  const warning = delay.warning ? t(delay.warning) : "";
  const held = status.outputsHeld && !outputsRunning && ingest.publishing ? t("banner.held") : "";
  // video leaving OBS around this application is not delayed or protected
  const others = status.obs.otherOutputs || [];
  // with a vertical input, an output may well be feeding it: say what is unknown
  const bypass = others.length ? fill(status.vertical ? "banner.bypassVertical" : "banner.bypass",
    { names: others.join(", "), server: status.vertical && status.vertical.server }) : "";
  const message = actionError ? t("error.command") + " " + actionError : bypass || warning || ingest.lastError || held;
  $("banner").dataset.tone = actionError || bypass || warning || ingest.lastError ? "bad" : "warn";
  text("banner", message);
  $("banner").hidden = !message;
}

function barItem(id, iconName, label) {
  const node = $(id);
  const key = iconName + label;
  if (node.dataset.shown === key) return;
  node.dataset.shown = key;
  node.replaceChildren(icon(iconName), element("span", { textContent: label }));
}

// ---- status loop ----

let polling = false;

// The chat window only shows the chat: it takes no command meant for the main
// window, and raises no alert or dialog of its own.
const POPOUT = new URLSearchParams(location.search).has("popout");
let shownRevision; // of the settings the page was drawn from

async function refresh() {
  try {
    if (!settings) await loadPreferences();
    status = await request("GET", POPOUT ? "status" : "window/status");
    sample(status);
    if (!POPOUT) followWindowCommand(status).catch(() => {});
    await followSettings(status.settingsRevision);
    renderShell();
    renderShared(status);
    const page = PAGES[currentPage];
    if (page && page.render) page.render(status);
    if (!POPOUT) {
      renderWizard();
      followUpdate();
      checkAlerts().catch(() => {});
    }
  } catch (error) {
    // never keep showing a state the engine no longer confirms
    status = null;
    renderShared(null);
    $("banner").textContent = `${t("unreachable")} (${error.message})`;
    $("banner").hidden = false;
    barItem("bar-engine", "circle-x", t("bar.engineLost"));
  }
}

// loop polls less often while the window is minimized or covered.
async function loop() {
  if (!polling) {
    polling = true;
    await refresh();
    polling = false;
  }
  // a command waits 3 s for the window, covered or not
  setTimeout(loop, document.hidden ? (window.ldcWindow ? 1000 : 3000) : 500);
}

// followSettings picks up settings changed elsewhere, such as by a script or an
// integration. A form the user has edited is left as it is, and they are told.
async function followSettings(revision) {
  // while a write is unanswered its revision is not known to be this window's
  if (revision === shownRevision || writing) return;
  const first = shownRevision === undefined;
  let reached = shownRevision;
  while (reached !== revision && ownRevisions.has(reached)) {
    const next = ownRevisions.get(reached);
    ownRevisions.delete(reached);
    reached = next;
  }
  const own = reached === revision;
  shownRevision = revision;
  if (first) return;
  await loadPreferences();
  const page = PAGES[currentPage];
  if (formTouched && !own) toast(t("settings.changedElsewhere"));
  else if (!own && page && page.load) await page.load();
}

$("conflict-reload").onclick = () => location.reload();

async function loadPreferences() {
  settings = await request("GET", "settings");
  language = settings.interface.language;
  applyTheme(settings.interface.theme);
  translate();
  if (typeof applyColors === "function") applyColors();
  // names set from the visible text follow the language too
  if (typeof applySidebar === "function") applySidebar();
  if (currentPage) $("page-title").textContent = t("nav." + currentPage);
}
