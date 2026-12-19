"use strict";

// The delay presets: named, ordered, and with an identity that survives renaming
// and reordering, so shortcuts and integrations keep pointing at them.

const MAX_PRESETS = 12;

function presetRow(preset) {
  const name = element("input", { className: "name", maxLength: 40, value: preset.name || "", placeholder: t("presets.name") });
  name.setAttribute("aria-label", t("presets.name"));
  const time = element("input", { type: "number", min: 1, max: 3600, step: 1, required: true, value: preset.seconds || "" });
  time.setAttribute("aria-label", t("hotkey.seconds"));
  const tool = (label, iconName, onclick) => {
    const node = element("button", { type: "button", className: "icon-only", title: t(label), onclick }, icon(iconName));
    node.setAttribute("aria-label", t(label));
    return node;
  };
  const row = element("div", { className: "preset-row" }, name, time,
    tool("presets.up", "arrow-up", () => movePreset(row, -1)),
    tool("presets.down", "arrow-down", () => movePreset(row, 1)),
    tool("presets.default", "check", async () => {
      const value = Number(time.value);
      const before = settings.revision;
      const saved = await act("PUT", "settings", { defaultDelaySeconds: value }, before);
      if (saved) {
        // the list does not hold the default delay: it is as current as before
        if (presetsBase === before) presetsBase = saved.revision;
        await loadPreferences();
        toast(fill("presets.defaultSet", { delay: seconds(value) }));
      } else toast(actionError);
    }),
    tool("profile.duplicate", "copy", () => {
      addPreset({ name: name.value && name.value + " 2", seconds: Number(time.value) }, row);
    }),
    tool("profile.delete", "trash-2", async () => {
      // say what stops working before it does; integrations keep their own
      // reference, which cannot be listed from here
      const users = settings.hotkeyProfiles.flatMap((p) => p.hotkeys
        .filter((h) => h.action === "preset" && h.preset === preset.id && h.keys).map((h) => profileName(p) + ": " + h.keys));
      const uses = users.length ? fill("presets.deleteAsk", { list: users.join(", ") }) : t("presets.deletePlain");
      // a preset never saved is referenced by nothing
      if (preset.id && !(await confirmAction(uses + " " + t("presets.deleteIntegrations"), t("profile.delete")))) return;
      row.remove();
      presetsDirty(true);
    }));
  row.read = () => ({ id: preset.id, name: name.value.trim(), seconds: Number(time.value) });
  return row;
}

function movePreset(row, direction) {
  const other = direction < 0 ? row.previousElementSibling : row.nextElementSibling;
  if (!other) return;
  const focused = document.activeElement;
  if (direction < 0) other.before(row);
  else other.after(row);
  focused.focus();
  presetsDirty(true);
}

const randomID = (prefix) => prefix + Array.from(crypto.getRandomValues(new Uint8Array(6)), (b) => b.toString(16).padStart(2, "0")).join("");

function addPreset(values, after) {
  if ($("preset-rows").children.length >= MAX_PRESETS) return toast(t("presets.full"));
  const row = presetRow({ ...values, id: randomID("p") });
  if (after) after.after(row);
  else $("preset-rows").append(row);
  presetsDirty(true);
  row.querySelector("input").focus();
}

function presetsDirty(dirty) {
  $("preset-dirty").hidden = !dirty;
  $("preset-discard").disabled = !dirty;
  $("preset-error").hidden = true;
}

function showPresets(list, step) {
  $("preset-rows").replaceChildren(...list.map(presetRow));
  $("preset-step").value = step;
}

let presetsBase; // the revision the list was filled with

async function loadPresets() {
  await loadPreferences();
  presetsBase = settings.revision;
  showPresets(settings.presetList, settings.adjustStepSeconds);
  presetsDirty(false);
}

$("presets-form").addEventListener("input", () => presetsDirty(true));
$("preset-add").onclick = () => addPreset({ seconds: 30 });
$("preset-discard").onclick = () => loadPresets().catch((error) => toast(error.message));
$("preset-defaults").onclick = async () => {
  const defaults = (await request("GET", "defaults")).settings;
  showPresets(defaults.presetList, defaults.adjustStepSeconds);
  presetsDirty(true);
};
$("presets-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const presetList = [...$("preset-rows").children].map((row) => row.read());
  if (!presetList.length || presetList.some((p) => !Number.isInteger(p.seconds) || p.seconds < 1 || p.seconds > 3600)) {
    text("preset-error", t("presets.invalid"));
    $("preset-error").hidden = false;
    return;
  }
  const presets = [...new Set(presetList.map((p) => p.seconds))].sort((a, b) => a - b);
  if (await act("PUT", "settings", { presetList, presets, adjustStepSeconds: Number($("preset-step").value) }, presetsBase)) {
    await loadPresets();
    toast(t("saved"));
  } else {
    text("preset-error", actionError);
    $("preset-error").hidden = false;
  }
});

PAGES.delay.load = async () => {
  if ($("preset-dirty").hidden) await loadPresets();
};
