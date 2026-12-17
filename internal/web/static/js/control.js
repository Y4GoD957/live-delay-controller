"use strict";

// The state header and the delay controls, shared by the dashboard, the delay
// and protection pages and compact mode. They only ever show what the engine
// reported; without a report they say so.

// MODES: how each state looks. Only "protected" claims protection is enforced.
const MODES = {
  unknown: { tone: "bad", icon: "circle-question-mark" },
  offline: { tone: "", icon: "circle" },
  normal: { tone: "good", icon: "radio" },
  buffering: { tone: "warn", icon: "loader-circle" },
  delayed: { tone: "info", icon: "timer" },
  transition: { tone: "warn", icon: "loader-circle" },
  arming: { tone: "warn", icon: "shield" },
  protected: { tone: "shield", icon: "shield-check" },
  degraded: { tone: "warn", icon: "shield-alert" },
  error: { tone: "bad", icon: "triangle-alert" },
};

function modeOf(delay, publishing) {
  if (delay.protection !== "disabled") {
    return { arming: "arming", protected: "protected", transitioning: "transition", degraded: "degraded", error: "error" }[delay.protection] || "unknown";
  }
  if (delay.state === "error") return "error";
  if (!publishing && !delay.covering && delay.state !== "delayed") return "offline";
  return { live: "normal", idle: "offline", delayed: "delayed", buffering: "buffering", transition: "transition" }[delay.state] || "unknown";
}

// onAir says what viewers are being sent.
function onAir(delay, publishing) {
  if (delay.covering) return "screen";
  if (delay.protection === "error") return "nothing";
  if (!publishing && delay.state !== "delayed") return "nothing";
  return delay.appliedSeconds > 0 ? "delayed" : "live";
}

function describe(mode, delay) {
  const values = { requested: seconds(delay.requestedSeconds), applied: seconds(delay.appliedSeconds) };
  if (delay.covering) return fill("about.covering", values);
  if (mode === "offline" && delay.requestedSeconds > 0) return fill("about.offlinePending", values);
  if (mode === "error" && delay.protection !== "disabled") return t("about.protectionError");
  return fill("about." + mode, values);
}

const protectedNow = () => status !== null && status.delay.protection !== "disabled";

// requestDelay changes the delay, asking first when that would weaken an active
// protection.
async function requestDelay(value) {
  if (protectedNow() && value === 0) {
    if (!(await confirmAction(t("confirm.liveProtected"), t("action.live")))) return;
    await act("POST", "delay/disable", { confirm: true });
    return;
  } else if (protectedNow() && value < status.delay.requestedSeconds) {
    if (!(await confirmAction(fill("confirm.lower", { delay: seconds(value) }), t("action.apply")))) return;
    await act("POST", "protection/change", { seconds: value, confirm: true });
    return;
  }
  await act("POST", "delay/set", { seconds: value });
}

// nextPreset is the preset one step above or below the requested delay.
function nextPreset(direction) {
  if (!status || !settings) return null;
  const current = status.delay.requestedSeconds;
  const step = settings.adjustStepSeconds;
  if (step > 0) {
    const next = Math.min(Math.max(current + direction * step, 0), status.delay.maxSeconds);
    return next === current ? null : next;
  }
  const values = [0, ...settings.presets].filter((v) => v <= status.delay.maxSeconds);
  const found = direction > 0 ? values.find((v) => v > current) : values.filter((v) => v < current).pop();
  return found ?? null;
}

const role = (root, name) => root.querySelector(`[data-role="${name}"]`);

function instantiate(host, template) {
  host.append($(template).content.cloneNode(true));
  for (const spot of host.querySelectorAll("[data-icon]")) spot.replaceChildren(icon(spot.dataset.icon));
}

function renderHero(host, current) {
  const { delay, buffer, ingest, platforms, outputsRunning } = current || {};
  const mode = current ? modeOf(delay, ingest.publishing) : "unknown";
  const look = MODES[mode];
  host.dataset.tone = look.tone;
  host.dataset.mode = mode;
  setIcon(role(host, "icon"), look.icon);
  host.querySelector(".state").className = "state" + (look.tone ? " tone-" + look.tone : "");
  text(role(host, "mode"), t("mode." + mode));

  const progress = role(host, "progress");
  if (!current) {
    text(role(host, "description"), t("about.unknown"));
    text(role(host, "applied"), "–");
    progress.hidden = true;
    for (const name of ["requested", "air", "protection", "receiving", "buffer"]) text(role(host, name), "–");
    return;
  }
  text(role(host, "description"), describe(mode, delay));
  text(role(host, "applied"), delay.covering ? "—" : seconds(delay.appliedSeconds));
  // while the transition screen is on air there is no gameplay delay to show
  role(host, "applied").classList.toggle("none", delay.covering);

  progress.hidden = !(delay.progress < 1 && delay.requestedSeconds > 0);
  progress.firstElementChild.style.width = delay.progress * 100 + "%";
  progress.setAttribute("aria-valuenow", Math.round(delay.progress * 100));

  text(role(host, "requested"), delay.requestedSeconds > 0 ? seconds(delay.requestedSeconds) : t("delay.none"));
  const air = onAir(delay, ingest.publishing);
  text(role(host, "air"), fill("air." + air, { applied: seconds(delay.appliedSeconds) }));
  role(host, "air").className = delay.exposed && air !== "nothing" && delay.requestedSeconds > 0 ? "tone-warn" : "";
  text(role(host, "protection"), t("protection." + delay.protection));
  const enabled = platforms.filter((p) => p.enabled).length;
  const connected = platforms.filter((p) => p.state === "connected").length;
  text(role(host, "receiving"), outputsRunning ? fill("count.of", { count: connected, total: enabled }) : t("pill.outputsOff"));
  role(host, "receiving").className = outputsRunning && connected < enabled ? "tone-warn" : "";
  text(role(host, "buffer"), buffer.seconds > 0 ? seconds(buffer.seconds) : "–");
}

function wireControls(host) {
  role(host, "enable").onclick = () => requestDelay(settings.defaultDelaySeconds);
  role(host, "live").onclick = () => requestDelay(0);
  role(host, "protect").onclick = async () => {
    if (!protectedNow()) return act("POST", "protection/enable");
    if (await confirmAction(t("confirm.unprotect"), t("action.unprotect"))) await act("POST", "protection/disable");
  };
  for (const [name, direction] of [["lower", -1], ["raise", 1]]) {
    role(host, name).onclick = () => {
      const value = nextPreset(direction);
      if (value !== null) requestDelay(value);
    };
  }
  const form = role(host, "custom");
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    requestDelay(Number(form.elements.seconds.value));
  });
}

function renderControls(host, current) {
  for (const control of host.querySelectorAll("button, input")) control.disabled = !current || !settings;
  if (!current || !settings) return;
  const { delay } = current;

  const enable = role(host, "enable");
  const active = delay.requestedSeconds > 0;
  text(enable.lastElementChild, active
    ? fill("action.delaySet", { delay: seconds(delay.requestedSeconds) })
    : fill("action.enableWith", { delay: seconds(settings.defaultDelaySeconds) }));
  enable.disabled = active;
  role(host, "live").disabled = !active;

  const protect = role(host, "protect");
  const armed = delay.protection !== "disabled";
  protect.className = armed ? "large" : "large shield";
  setIcon(protect.firstElementChild, armed ? "shield-off" : "shield");
  text(protect.lastElementChild, armed ? t("action.unprotect")
    : fill("action.protectWith", { delay: seconds(delay.requestedSeconds || delay.protectionSeconds) }));

  for (const [name, direction] of [["lower", -1], ["raise", 1]]) {
    const value = nextPreset(direction);
    const control = role(host, name);
    control.disabled = value === null;
    text(control.lastElementChild, value === null ? "" : seconds(value));
    control.setAttribute("aria-label", t("action." + name) + (value === null ? "" : " " + seconds(value)));
    control.title = t("action." + name);
  }

  const box = role(host, "presets");
  const list = settings.presetList;
  const shown = JSON.stringify(list) + language;
  if (box.dataset.values !== shown) {
    box.dataset.values = shown;
    box.replaceChildren(...list.map(({ name, seconds: value }) => {
      const preset = element("button", { type: "button", textContent: name ? name + " · " + value + " s" : value + " s", onclick: () => requestDelay(value) });
      preset.dataset.seconds = value;
      return preset;
    }));
  }
  let tooLong = false;
  for (const preset of box.children) {
    const value = Number(preset.dataset.seconds);
    preset.disabled = value > delay.maxSeconds;
    tooLong ||= preset.disabled;
    preset.title = preset.disabled ? fill("delay.overMaximum", { max: seconds(delay.maxSeconds) }) : "";
    preset.setAttribute("aria-pressed", String(value === delay.requestedSeconds));
  }
  const note = role(host, "limit");
  note.hidden = !tooLong;
  text(note, fill("delay.overMaximum", { max: seconds(delay.maxSeconds) }));
  host.querySelector("input[name=seconds]").max = delay.maxSeconds;
}

const heroes = [...document.querySelectorAll("[data-hero]")];
const controls = [...document.querySelectorAll("[data-controls]")];
for (const host of heroes) instantiate(host, "tpl-hero");
for (const host of controls) {
  instantiate(host, "tpl-controls");
  wireControls(host);
}

// renderShared updates the headers and controls of the visible page.
function renderShared(current) {
  const visible = (node) => !node.closest(".page").hidden;
  heroes.filter(visible).forEach((host) => renderHero(host, current));
  controls.filter(visible).forEach((host) => renderControls(host, current));
}
