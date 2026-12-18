"use strict";

// User themes: colors only, over the built-in dark or light appearance. The
// engine accepts nothing but known tokens with #rrggbb values, and only those
// are ever set on the page.

const THEME_TOKENS = ["accent", "bg", "sidebar", "surface", "elevated", "border", "text", "muted", "accent-text", "on-accent",
  "nav-selected", "graph", "chat-bg", "chat-text", "success", "warning", "error", "shield"];
const HEX = /^#[0-9a-f]{6}$/i;
let draft = null; // the theme being edited, previewed but not saved

function paint(colors) {
  const style = document.documentElement.style;
  const valid = (token) => colors && HEX.test(colors[token] || "");
  for (const token of THEME_TOKENS) {
    if (valid(token)) style.setProperty("--" + token, colors[token]);
    else style.removeProperty("--" + token);
  }
  // hovering the primary button keeps the chosen accent
  if (valid("accent")) style.setProperty("--accent-hover", colors.accent);
  else style.removeProperty("--accent-hover");
}

const activeTheme = () => settings.themes.find((x) => x.id === settings.activeTheme);

// applyColors shows the saved theme, or the one being edited. A saved theme that
// would leave the application unreadable is not applied, so there is a way back.
function applyColors() {
  const theme = draft || activeTheme();
  paint(theme && theme.colors);
  if (theme && !previewing() && unreadable()) paint(null);
}

// previewing is true while there are changes not saved yet.
function previewing() {
  const saved = activeTheme();
  return !!draft && !!saved && JSON.stringify(draft.colors) !== JSON.stringify(saved.colors);
}

// unreadable is stricter than the warnings: text that can hardly be seen at all.
const ESSENTIAL = [["text", "bg"], ["text", "sidebar"], ["text", "surface"], ["text", "elevated"], ["on-accent", "accent"]];
const unreadable = () => ESSENTIAL.some(([front, back]) => contrast(currentColor(front), currentColor(back)) < 2);

// currentColor reads what the page shows for a token, as #rrggbb.
function currentColor(token) {
  const probe = element("span", {});
  probe.style.color = "var(--" + token + ")";
  document.body.append(probe);
  const parts = getComputedStyle(probe).color.match(/\d+/g) || [0, 0, 0];
  probe.remove();
  return "#" + parts.slice(0, 3).map((v) => Number(v).toString(16).padStart(2, "0")).join("");
}

function luminance(hex) {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a, b) {
  const [high, low] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (high + 0.05) / (low + 0.05);
}

// The pairs that must stay readable.
const PAIRS = [["text", "bg", 4.5], ["text", "surface", 4.5], ["muted", "surface", 4.5], ["on-accent", "accent", 4.5],
  ["chat-text", "chat-bg", 4.5], ["success", "surface", 3], ["warning", "surface", 3], ["error", "surface", 3], ["shield", "surface", 3]];

function showContrast() {
  const problems = draft ? PAIRS.filter(([front, back, min]) => contrast(currentColor(front), currentColor(back)) < min) : [];
  $("theme-contrast").replaceChildren(...problems.map(([front, back]) => element("li", { className: "alert small" },
    icon("triangle-alert"), element("span", { textContent: fill("appearance.lowContrast", { front: t("color." + front), back: t("color." + back) }) }))));
}

function colorField(token) {
  const value = draft && draft.colors[token] ? draft.colors[token] : currentColor(token);
  const picker = element("input", { type: "color", value, disabled: !draft });
  picker.setAttribute("aria-label", t("color." + token));
  const hex = element("input", { type: "text", value, maxLength: 7, disabled: !draft, spellcheck: false });
  hex.setAttribute("aria-label", t("color." + token) + " (HEX)");
  const set = (color) => {
    draft.colors[token] = color.toLowerCase();
    applyColors();
    showContrast();
  };
  picker.oninput = () => {
    hex.value = picker.value;
    set(picker.value);
  };
  hex.oninput = () => {
    const color = hex.value.startsWith("#") ? hex.value : "#" + hex.value;
    hex.setAttribute("aria-invalid", String(!HEX.test(color)));
    if (!HEX.test(color)) return;
    picker.value = color;
    set(color);
  };
  return element("div", { className: "field" }, element("span", { className: "label", textContent: t("color." + token) }),
    element("div", { className: "input-group" }, picker, hex));
}

function showColorFields() {
  $("theme-colors").replaceChildren(...THEME_TOKENS.map(colorField));
  showContrast();
}

let appearanceBase; // the revision the page was filled with

function showAppearance() {
  appearanceBase = settings.revision;
  const builtin = ["system", "light", "dark"].map((v) => element("option", { value: "builtin:" + v, textContent: t("theme." + v) }));
  $("theme-select").replaceChildren(...builtin, ...settings.themes.map((x) => element("option", { value: x.id, textContent: x.name })));
  const custom = activeTheme();
  $("theme-select").value = custom ? custom.id : "builtin:" + settings.interface.theme;
  draft = custom ? { ...custom, colors: { ...custom.colors } } : null;
  applyTheme(settings.interface.theme);
  applyColors();
  $("theme-builtin").hidden = !!draft;
  $("theme-actions").hidden = !draft;
  for (const id of ["theme-rename", "theme-delete", "theme-duplicate", "theme-export"]) $(id).disabled = !draft;
  $("theme-error").hidden = true;
  showColorFields();
}

function themeError(message) {
  text("theme-error", message);
  $("theme-error").hidden = false;
}

async function saveThemes(themes, active, theme = settings.interface.theme) {
  if (!(await act("PUT", "settings", { themes, activeTheme: active, interface: { ...settings.interface, theme } }, appearanceBase ?? settings.revision))) {
    themeError(actionError);
    return false;
  }
  await loadPreferences();
  showAppearance();
  return true;
}

function addTheme(name, base, colors) {
  const theme = { id: randomID("t"), name: name.slice(0, 40), base, colors };
  return saveThemes([...settings.themes, theme], theme.id);
}

$("theme-select").onchange = () => {
  const value = $("theme-select").value;
  if (value.startsWith("builtin:")) saveThemes(settings.themes, "", value.slice(8));
  else saveThemes(settings.themes, value);
};
$("theme-new").onclick = async () => {
  const name = await askName(t("appearance.new"));
  if (name) await addTheme(name, document.documentElement.dataset.theme, {});
};
$("theme-duplicate").onclick = async () => {
  const name = await askName(t("profile.duplicate"), draft.name + " 2");
  if (name) await addTheme(name, draft.base, { ...draft.colors });
};
$("theme-rename").onclick = async () => {
  const name = await askName(t("profile.rename"), draft.name);
  if (name) await saveThemes(settings.themes.map((x) => (x.id === draft.id ? { ...x, name } : x)), draft.id);
};
$("theme-delete").onclick = async () => {
  if (!(await confirmAction(fill("appearance.deleteAsk", { name: draft.name }), t("profile.delete")))) return;
  await saveThemes(settings.themes.filter((x) => x.id !== draft.id), "");
};
$("theme-save").onclick = async () => {
  if (unreadable()) return themeError(t("appearance.unreadable"));
  if (await saveThemes(settings.themes.map((x) => (x.id === draft.id ? draft : x)), draft.id)) toast(t("saved"));
};
$("theme-cancel").onclick = () => showAppearance();
$("theme-reset").onclick = () => {
  draft.colors = {};
  applyColors();
  showColorFields();
};
$("theme-export").onclick = () => {
  const data = JSON.stringify({ format: "live-delay-controller-theme", name: draft.name, base: draft.base, colors: draft.colors }, null, 2);
  const url = URL.createObjectURL(new Blob([data + "\n"], { type: "application/json" }));
  element("a", { href: url, download: "theme-" + draft.name.replace(/[^\w-]+/g, "-") + ".json" }).click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
};
$("theme-import").onclick = () => $("theme-file").click();
$("theme-file").onchange = async () => {
  const [file] = $("theme-file").files;
  $("theme-file").value = "";
  if (!file) return;
  let theme;
  try {
    if (file.size > 20000) throw new Error();
    theme = JSON.parse(await file.text());
    if (theme.format !== "live-delay-controller-theme" || typeof theme.name !== "string") throw new Error();
  } catch {
    themeError(t("appearance.invalid"));
    return;
  }
  // the engine refuses anything that is not a known color
  await addTheme(theme.name || file.name, theme.base === "light" ? "light" : "dark", theme.colors || {});
};

PAGES.appearance = {
  async load() {
    await loadPreferences();
    showAppearance();
  },
};

// leaving the page without saving drops the preview
document.addEventListener("click", (event) => {
  if (draft && event.target.closest("#nav [data-page]:not([data-page=appearance]), #compact")) {
    draft = null;
    applyColors();
  }
});
