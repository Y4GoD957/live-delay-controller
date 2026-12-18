"use strict";

// SERVICES are the choices when adding a destination. An address is filled in
// only when the service publishes it in its own documentation (Twitch:
// https://dev.twitch.tv/docs/video-broadcast/reference/ingest).
const SERVICES = [
  { id: "youtube", name: "YouTube", url: "" },
  { id: "twitch", name: "Twitch", url: "rtmps://ingest.global-contribute.live-video.net/app" },
  { id: "kick", name: "Kick", url: "" },
  { id: "facebook", name: "Facebook", url: "" },
  { id: "custom", name: "", url: "" },
];

const knownService = (platform) => /youtube|twitch|kick|facebook/i.test(platform.name + " " + platform.url);

let editing = null;
let service = "custom";
const cards = new Map(); // id -> card

function destinationError(platform) {
  // without its video a vertical destination has nothing to send
  if (platform.vertical && platform.enabled && !(status.vertical && status.vertical.publishing)) {
    return t(status.vertical ? "vertical.noVideo" : "vertical.off");
  }
  if (platform.lastError) return adviceFor(platform.lastError) || t("platform.problem");
  return platform.hasStreamKey ? "" : t("platform.noKey");
}

function buildCard(id) {
  const parts = {
    name: element("h2", { className: "url" }),
    state: element("span", {}),
    url: element("p", { className: "muted small url" }),
    bitrate: element("dd"), uptime: element("dd"), reconnections: element("dd"), dropped: element("dd"),
    advice: element("p"),
    raw: element("code", { className: "url" }),
    test: element("p", { className: "small", role: "status" }),
    note: element("p", { className: "muted small", textContent: t("platform.unvalidated") }),
    toggle: button("", "square", () => togglePlatform(id)),
  };
  parts.details = element("details", {}, element("summary", { className: "small", textContent: t("platform.technical") }), parts.raw);
  parts.problem = element("div", { className: "alert" }, icon("triangle-alert"),
    element("div", {}, parts.advice, parts.details));
  const stat = (key, value) => element("div", {}, element("dt", { textContent: t(key) }), value);
  parts.root = element("article", { className: "card" },
    element("div", { className: "card-head" }, icon("radio-tower"), parts.name, element("span", { className: "spacer" }), parts.state),
    parts.url,
    element("dl", { className: "stats" },
      stat("platform.bitrate", parts.bitrate), stat("overview.uptime", parts.uptime),
      stat("platform.reconnections", parts.reconnections), stat("platform.dropped", parts.dropped)),
    parts.problem, parts.note, parts.test,
    element("div", { className: "row" },
      parts.toggle,
      button(t("platform.test"), "wifi", () => testPlatform(id)),
      button(t("platform.edit"), "pencil", () => openPlatform(platformByID(id))),
      element("span", { className: "spacer" }),
      button(t("platform.remove"), "trash-2", () => removePlatform(id), "danger")));
  parts.root.dataset.id = id;
  return parts;
}

const platformByID = (id) => status.platforms.find((p) => p.id === id);

function updateCard(card, p) {
  text(card.name, p.name);
  text(card.url, p.vertical ? t("vertical.badge") + " · " + p.url : p.url);
  const state = destinationBadge(p);
  if (card.state.dataset.shown !== state.dataset.shown) {
    card.state.replaceWith(state);
    card.state = state;
  }
  text(card.bitrate, p.state === "connected" ? bitrate(p.bitrateBps) : "–");
  text(card.uptime, duration(p.uptimeSeconds));
  text(card.reconnections, String(Math.max(0, p.connections - 1)));
  text(card.dropped, String(p.dropped));
  const problem = p.enabled ? destinationError(p) : "";
  card.problem.hidden = !problem;
  card.problem.dataset.tone = p.state === "failed" ? "bad" : "warn";
  text(card.advice, problem);
  card.details.hidden = !p.lastError;
  text(card.raw, p.lastError || "");
  card.note.hidden = !knownService(p);
  text(card.toggle.lastElementChild, t(p.enabled ? "platform.disable" : "platform.enable"));
  setToggleIcon(card.toggle, p.enabled ? "square" : "play");
}

function setToggleIcon(control, name) {
  if (control.dataset.icon === name) return;
  control.dataset.icon = name;
  control.firstElementChild.replaceWith(icon(name));
}

let cardLanguage = "";

PAGES.platforms = {
  render({ platforms, outputsRunning }) {
    $("start-outputs").disabled = outputsRunning || !platforms.some((p) => p.enabled);
    $("stop-outputs").disabled = !outputsRunning;
    if (cardLanguage !== language) {
      cardLanguage = language;
      cards.clear();
      $("platforms").replaceChildren();
    }
    $("no-platforms").hidden = platforms.length > 0;
    for (const [id, card] of cards) {
      if (!platforms.some((p) => p.id === id)) {
        card.root.remove();
        cards.delete(id);
      }
    }
    for (const p of platforms) {
      if (!cards.has(p.id)) {
        cards.set(p.id, buildCard(p.id));
        $("platforms").append(cards.get(p.id).root);
      }
      updateCard(cards.get(p.id), p);
    }
  },
};

// ---- actions ----

async function togglePlatform(id) {
  const p = platformByID(id);
  if (p.enabled && p.state === "connected" &&
      !(await confirmAction(fill("confirm.disable", { name: p.name }), t("platform.disable")))) return;
  if (!p.enabled && status.outputsRunning &&
      !(await confirmAction(fill("confirm.startNow", { name: p.name }), t("platform.enable")))) return;
  await act("PUT", "platforms/" + id, { name: p.name, url: p.url, enabled: !p.enabled }, p.revision);
}

async function testPlatform(id) {
  const card = cards.get(id);
  text(card.test, t("platform.testing"));
  const result = await act("POST", `platforms/${id}/test`);
  if (!result) return text(card.test, "");
  card.test.className = "small " + (result.reachable ? "tone-good" : "tone-bad");
  text(card.test, result.reachable
    ? fill("platform.reachable", { time: result.milliseconds })
    : adviceFor(result.error) || result.error);
}

async function removePlatform(id) {
  const p = platformByID(id);
  if (await confirmAction(`${p.name}: ${t("confirm.remove")}`, t("platform.remove"))) await act("DELETE", "platforms/" + id);
}

// ---- add and edit ----

function chooseService(id, fillIn) {
  service = id;
  for (const choice of $("services").children) choice.setAttribute("aria-pressed", String(choice.dataset.service === id));
  text("service-help", t("service." + id));
  if (!fillIn) return;
  const chosen = SERVICES.find((s) => s.id === id);
  $("p-name").value = chosen.name;
  $("p-url").value = chosen.url;
}

function showKey(visible) {
  $("p-key").type = visible ? "text" : "password";
  $("p-reveal").setAttribute("aria-pressed", String(visible));
  setIcon($("p-reveal").firstElementChild, visible ? "eye-off" : "eye");
  $("p-reveal").title = t(visible ? "platform.hide" : "platform.reveal");
  $("p-reveal").setAttribute("aria-label", $("p-reveal").title);
}

function openPlatform(platform) {
  editing = platform || null;
  $("platform-form").reset();
  $("p-error").hidden = true;
  showKey(false);
  $("services").replaceChildren(...SERVICES.map((s) => {
    const choice = element("button", { type: "button", textContent: s.name || t("platform.custom"), onclick: () => chooseService(s.id, true) });
    choice.dataset.service = s.id;
    return choice;
  }));
  $("services-field").hidden = !!platform;
  chooseService("custom", false);
  text("dialog-title", t(platform ? "platform.editTitle" : "platform.addTitle"));
  $("p-key").placeholder = platform && platform.hasStreamKey ? t("platform.keepKey") : "";
  if (platform) {
    $("p-name").value = platform.name;
    $("p-url").value = platform.url;
    $("p-enabled").checked = platform.enabled;
    $("p-vertical").checked = !!platform.vertical;
  }
  $("p-vertical-row").hidden = !(settings.vertical.enabled || (platform && platform.vertical));
  $("platform-dialog").showModal();
}

// publishesNow reports whether saving would start or restart sending to this
// destination right away.
function publishesNow(body) {
  if (!status || !status.outputsRunning || !body.enabled) return false;
  return !editing || !editing.enabled || editing.url !== body.url || body.streamKey !== "";
}

$("platform-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const body = {
    name: $("p-name").value,
    url: $("p-url").value.trim(),
    streamKey: $("p-key").value.trim(),
    enabled: $("p-enabled").checked,
    vertical: $("p-vertical").checked,
  };
  if (publishesNow(body) && !(await confirmAction(fill("confirm.startNow", { name: body.name }), t("action.save")))) return;
  const submit = event.submitter;
  if (submit.disabled) return;
  submit.disabled = true;
  try {
    await request(editing ? "PUT" : "POST", editing ? "platforms/" + editing.id : "platforms", body, editing ? editing.revision : undefined);
    $("p-key").value = "";
    $("platform-dialog").close();
    await refresh();
  } catch (error) {
    $("p-error").textContent = error.stale ? t("conflict.platform") : t("error.command") + " " + error.message;
    $("p-error").hidden = false;
  } finally {
    submit.disabled = false;
  }
});
// the key never stays in the page after the dialog is gone
$("platform-dialog").addEventListener("close", () => ($("p-key").value = ""));
$("p-reveal").onclick = () => showKey($("p-key").type === "password");
$("p-cancel").onclick = () => $("platform-dialog").close();
$("add-platform").onclick = () => openPlatform(null);
$("add-first-platform").onclick = () => openPlatform(null);
$("start-outputs").onclick = async () => {
  const count = status.platforms.filter((p) => p.enabled).length;
  if (await confirmAction(fill("confirm.start", { count }), t("platform.start"))) await act("POST", "outputs/start");
};
$("stop-outputs").onclick = async () => {
  if (await confirmAction(t("confirm.stop"), t("platform.stop"))) await act("POST", "outputs/stop", { confirm: true });
};
