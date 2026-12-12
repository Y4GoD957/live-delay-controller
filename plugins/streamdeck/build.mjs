// Builds the plugin folder: bundles the code and writes the manifest and icons.
import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { build } from "esbuild";

const here = dirname(fileURLToPath(import.meta.url));
const id = "com.y4god957.livedelaycontroller";
const out = join(here, `${id}.sdPlugin`);

await build({
  entryPoints: [join(here, "src/plugin.js")],
  outfile: join(out, "bin/plugin.js"),
  bundle: true,
  platform: "node",
  target: "node24",
  format: "esm",
  legalComments: "eof",
  // the WebSocket library underneath still uses require
  banner: { js: 'import { createRequire } from "node:module"; const require = createRequire(import.meta.url);' },
});
writeFileSync(join(out, "bin/package.json"), '{ "type": "module" }\n');

mkdirSync(join(out, "imgs"), { recursive: true });
mkdirSync(join(out, "ui"), { recursive: true });
for (const file of ["pi.html", "pi.js", "pi.css"]) copyFileSync(join(here, "src/ui", file), join(out, "ui", file));

// white monochrome glyphs, as the action list requires
const glyphs = {
  delay: '<circle cx="10" cy="11" r="7"/><path d="M10 7v4l3 2M8 2h4"/>',
  adjust: '<path d="M3 10h6M6 7v6M11 10h6"/>',
  preset: '<path d="M4 3h12v14l-6-4-6 4z"/>',
  protection: '<path d="M10 2l7 3v5c0 4-3 7-7 8-4-1-7-4-7-8V5z"/>',
  live: '<circle cx="10" cy="10" r="2"/><path d="M5 5a7 7 0 000 10M15 5a7 7 0 010 10"/>',
  window: '<rect x="2" y="4" width="16" height="12" rx="2"/><path d="M2 8h16"/>',
  status: '<path d="M2 10h4l2-6 4 12 2-6h4"/>',
  category: '<circle cx="10" cy="11" r="7"/><path d="M10 7v4l3 2M8 2h4"/>',
};
for (const [name, shapes] of Object.entries(glyphs)) {
  writeFileSync(join(out, "imgs", `${name}.svg`),
    `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="#FFFFFF" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${shapes}</svg>\n`);
}

// the plugin icon must be PNG: the same one the application draws itself
const icons = join(tmpdir(), "ldc-streamdeck-icons");
rmSync(icons, { recursive: true, force: true });
mkdirSync(icons, { recursive: true });
execFileSync("go", ["run", "./packaging/mkicon", "-dir", icons, "-sizes", "256,512"], { cwd: join(here, "../.."), stdio: "inherit" });
copyFileSync(join(icons, "icon256.png"), join(out, "imgs/plugin.png"));
copyFileSync(join(icons, "icon512.png"), join(out, "imgs/plugin@2x.png"));

const actions = [
  ["delay", "Delay", "Turn the delay on, off or set it", ["Keypad"]],
  ["adjust", "Adjust delay", "Increase or decrease the delay; turn the dial on Stream Deck +", ["Keypad", "Encoder"]],
  ["preset", "Delay preset", "Apply one of your presets", ["Keypad"]],
  ["protection", "Stream protection", "Stream sniping protection; hold to remove it", ["Keypad"]],
  ["live", "Return to live", "Hold to go back to live", ["Keypad"]],
  ["window", "Application window", "Show, hide or move the Live Delay Controller window", ["Keypad"]],
  ["status", "Status", "Delay state, OBS video or a destination", ["Keypad"]],
];

writeFileSync(join(out, "manifest.json"), JSON.stringify({
  $schema: "https://schemas.elgato.com/streamdeck/plugins/manifest.json",
  UUID: id,
  Name: "Live Delay Controller",
  Version: "0.1.0.0",
  Author: "Y4GoD957",
  Description: "Control Live Delay Controller: stream delay and stream sniping protection.",
  Category: "Live Delay Controller",
  CategoryIcon: "imgs/category",
  Icon: "imgs/plugin",
  CodePath: "bin/plugin.js",
  PropertyInspectorPath: "ui/pi.html",
  SDKVersion: 2,
  Software: { MinimumVersion: "7.1" },
  OS: [{ Platform: "windows", MinimumVersion: "10" }],
  Nodejs: { Version: "24" },
  Actions: actions.map(([kind, name, tooltip, controllers]) => ({
    UUID: `${id}.${kind}`,
    Name: name,
    Tooltip: tooltip,
    Icon: `imgs/${kind}`,
    Controllers: controllers,
    DisableAutomaticStates: true,
    States: [{ Image: `imgs/${kind}` }],
    ...(controllers.includes("Encoder") && {
      Encoder: { layout: "$B1", TriggerDescription: { Rotate: "Change the delay", Push: "Turn the delay on" } },
    }),
  })),
}, null, 2) + "\n");
