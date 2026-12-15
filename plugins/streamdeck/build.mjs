// Builds the plugin folder: bundles the code and writes the manifest and icons.
import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { build } from "esbuild";

import { GLYPHS } from "./src/glyphs.js";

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
const glyphs = { ...GLYPHS, category: GLYPHS.delay };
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
  ["preset", "Delay preset", "Apply one of your presets; turn the dial on Stream Deck + to choose", ["Keypad", "Encoder"]],
  ["protection", "Stream protection", "Stream sniping protection; hold to remove it", ["Keypad"]],
  ["live", "Return to live", "Hold to go back to live", ["Keypad"]],
  ["window", "Application window", "Show, hide or move the Live Delay Controller window", ["Keypad"]],
  ["status", "Status", "Delay state, OBS video or a destination", ["Keypad"]],
];

// Stream Deck replaces an installed plugin only with a higher version, so it
// follows the application's: 0.1.0-alpha.6 is 0.1.0.6, and a release without a
// suffix sorts above its pre-releases.
const [, numbers, suffix] = /^(\d+\.\d+\.\d+)(?:-[A-Za-z]+\.(\d+))?$/.exec(process.env.LDC_VERSION || "0.0.0-dev.0") ??
  (() => { throw new Error(`unexpected version ${process.env.LDC_VERSION}`); })();

writeFileSync(join(out, "manifest.json"), JSON.stringify({
  $schema: "https://schemas.elgato.com/streamdeck/plugins/manifest.json",
  UUID: id,
  Name: "Live Delay Controller",
  Version: `${numbers}.${suffix ?? 9999}`,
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
      Encoder: {
        layout: "$B1",
        TriggerDescription: kind === "preset"
          ? { Rotate: "Choose a preset", Push: "Apply it" }
          : { Rotate: "Change the delay", Push: "Turn the delay on" },
      },
    }),
  })),
}, null, 2) + "\n");
