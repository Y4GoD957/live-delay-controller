// What a key shows. Every state is written out in words; color only repeats it.

import { GLYPHS } from "./glyphs.js";

export const MODES = {
  unpaired: { label: "PAIR", color: "#374151" },
  offline: { label: "OFFLINE", color: "#374151" },
  // the application and the plugin do not speak the same version
  oldApp: { label: "UPDATE APP", color: "#991b1b" },
  oldPlugin: { label: "UPDATE PLUGIN", color: "#991b1b" },
  live: { label: "LIVE", color: "#166534" },
  delayed: { label: "DELAYED", color: "#1e40af" },
  arming: { label: "ARMING", color: "#92400e" },
  protected: { label: "PROTECTED", color: "#5b21b6" },
  degraded: { label: "DEGRADED", color: "#92400e" },
  error: { label: "ERROR", color: "#991b1b" },
};

// modeOf is the mode to show: PROTECTED only when the engine says it enforces it.
export function modeOf(client) {
  if (client.link !== "online") return MODES[client.link] ? client.link : "offline";
  return MODES[client.state.mode] ? client.state.mode : "error";
}

const escape = (text) => String(text).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const short = (text, n) => ([...String(text)].length > n ? [...String(text)].slice(0, n - 1).join("") + "…" : String(text));

// ink is the text color that stays readable on a background.
function ink(background) {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(background.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.18 ? "#000000" : "#ffffff";
}

// keyImage draws a 144 px key: an icon, what the button does, its value and the
// state. accent is the user's own color.
export function keyImage({ title = "", value = "", footer = "", color = "#374151", accent = "", icon = "" }) {
  const background = /^#[0-9a-f]{6}$/i.test(accent) ? accent : color;
  const text = ink(background);
  const glyph = GLYPHS[icon];
  const line = (y, size, weight, content) =>
    `<text x="72" y="${y}" font-family="Segoe UI,Arial,sans-serif" font-size="${size}" font-weight="${weight}" fill="${text}" text-anchor="middle">${escape(content)}</text>`;
  const long = [...String(value)].length > 5;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="144" height="144">` +
    `<rect width="144" height="144" rx="16" fill="${background}"/>` +
    (glyph
      ? `<g transform="translate(57 8) scale(1.5)" fill="none" stroke="${text}" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${glyph}</g>`
      : "") +
    line(glyph ? 57 : 34, glyph ? 18 : 20, 600, short(title, 13)) +
    line(glyph ? 98 : 90, long ? 28 : glyph ? 36 : 44, 700, short(value, 9)) +
    line(130, footer.length > 9 ? 17 : 22, 700, short(footer, 13)) +
    `</svg>`;
  return "data:image/svg+xml;base64," + Buffer.from(svg).toString("base64");
}

export const seconds = (value) => `${Math.round(value)} s`;
