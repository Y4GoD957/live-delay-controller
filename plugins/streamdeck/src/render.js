// What a key shows. Every state is written out in words; color only repeats it.

export const MODES = {
  unpaired: { label: "PAIR", color: "#374151" },
  offline: { label: "OFFLINE", color: "#374151" },
  live: { label: "LIVE", color: "#166534" },
  delayed: { label: "DELAYED", color: "#1e40af" },
  arming: { label: "ARMING", color: "#92400e" },
  protected: { label: "PROTECTED", color: "#5b21b6" },
  degraded: { label: "DEGRADED", color: "#92400e" },
  error: { label: "ERROR", color: "#991b1b" },
};

// modeOf is the mode to show: PROTECTED only when the engine says it enforces it.
export function modeOf(client) {
  if (client.link !== "online") return client.link === "unpaired" ? "unpaired" : "offline";
  return MODES[client.state.mode] ? client.state.mode : "error";
}

const escape = (text) => String(text).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const short = (text, n) => ([...String(text)].length > n ? [...String(text)].slice(0, n - 1).join("") + "…" : String(text));

// keyImage draws a 144 px key: what the button does, its value and the state.
export function keyImage({ title = "", value = "", footer = "", color = "#374151", accent = "" }) {
  const background = /^#[0-9a-f]{6}$/i.test(accent) ? accent : color;
  const line = (y, size, weight, text) =>
    `<text x="72" y="${y}" font-family="Segoe UI,Arial,sans-serif" font-size="${size}" font-weight="${weight}" fill="#ffffff" text-anchor="middle">${escape(text)}</text>`;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="144" height="144">` +
    `<rect width="144" height="144" rx="16" fill="${background}"/>` +
    line(34, 20, 600, short(title, 13)) +
    line(90, [...String(value)].length > 5 ? 28 : 44, 700, short(value, 9)) +
    line(128, footer.length > 9 ? 18 : 22, 700, short(footer, 12)) +
    `</svg>`;
  return "data:image/svg+xml;base64," + Buffer.from(svg).toString("base64");
}

export const seconds = (value) => `${Math.round(value)} s`;
