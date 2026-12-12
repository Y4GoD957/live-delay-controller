// The built plugin against the real application, with the Stream Deck software
// simulated: it speaks the same WebSocket protocol and sends key and dial events.
// No Stream Deck hardware or software is involved.
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import net from "node:net";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { after, before, test } from "node:test";
import { fileURLToPath } from "node:url";

import { WebSocketServer } from "ws";

const root = join(dirname(fileURLToPath(import.meta.url)), "../../..");
const pluginDir = join(root, "plugins/streamdeck/com.y4god957.livedelaycontroller.sdPlugin");
const id = "com.y4god957.livedelaycontroller";

const freePort = () => new Promise((resolve) => {
  const server = net.createServer().listen(0, "127.0.0.1", () => {
    const { port } = server.address();
    server.close(() => resolve(port));
  });
});

async function until(what, ok, limit = 10000) {
  const deadline = Date.now() + limit;
  while (Date.now() < deadline) {
    const value = await ok();
    if (value) return value;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  throw new Error("timed out waiting for " + what);
}

let dir, app, api, token, plugin, server, socket;
let globals = {};
const sent = []; // everything the plugin told the software
const settingsByContext = new Map();

const call = async (method, path, body, auth = token) => {
  const response = await fetch(`http://${api}/api/${path}`, {
    method, headers: { Authorization: `Bearer ${auth}` }, body: body && JSON.stringify(body),
  });
  return response.status === 204 ? null : response.json();
};

const emit = (event, kind, context, payload = {}, extra = {}) => socket.send(JSON.stringify({
  event, action: `${id}.${kind}`, context, device: "dev1", ...extra,
  payload: { settings: settingsByContext.get(context), coordinates: { column: 0, row: 0 }, controller: "Keypad", isInMultiAction: false, ...payload },
}));

function appear(kind, context, settings, controller = "Keypad") {
  settingsByContext.set(context, settings);
  emit("willAppear", kind, context, { controller });
}

const press = (kind, context) => (emit("keyDown", kind, context), emit("keyUp", kind, context));

// the text drawn on the latest image of a key
function shown(context) {
  const image = sent.findLast((m) => m.event === "setImage" && m.context === context)?.payload.image;
  if (!image) return "";
  const svg = Buffer.from(image.split(",")[1], "base64").toString();
  return [...svg.matchAll(/<text[^>]*>([^<]*)<\/text>/g)].map((m) => m[1].replace(/&#(\d+);/g, (_, c) => String.fromCharCode(c))).join("|");
}

before(async () => {
  dir = mkdtempSync(join(tmpdir(), "ldc-sd-"));
  const exe = join(dir, "ldc.exe");
  execFileSync("go", ["build", "-o", exe, "./cmd/ldc"], { cwd: root });
  api = `127.0.0.1:${await freePort()}`;
  writeFileSync(join(dir, "config.json"), JSON.stringify({ apiAddress: api, ingestAddress: `127.0.0.1:${await freePort()}` }));
  app = spawn(exe, ["-config", join(dir, "config.json"), "-no-tray", "-no-hotkeys"], { stdio: "ignore" });
  await until("the application", () => fetch(`http://${api}/api/health`).then((r) => r.ok, () => false));
  token = readFileSync(join(dir, "api-token"), "utf8").trim();
  globals = { address: api };

  server = new WebSocketServer({ port: 0, host: "127.0.0.1" });
  await new Promise((resolve) => server.on("listening", resolve));
  const connected = new Promise((resolve) => server.on("connection", resolve));
  const info = {
    application: { font: "", language: "en", platform: "windows", platformVersion: "10", version: "7.1.0" },
    plugin: { uuid: id, version: "0.1.0.0" }, devicePixelRatio: 2, colors: {},
    devices: [{ id: "dev1", name: "Simulated", size: { columns: 5, rows: 3 }, type: 0 }],
  };
  plugin = spawn(process.execPath, ["bin/plugin.js", "-port", String(server.address().port), "-pluginUUID", "test",
    "-registerEvent", "registerPlugin", "-info", JSON.stringify(info)], { cwd: pluginDir, stdio: ["ignore", "inherit", "inherit"] });
  socket = await connected;
  socket.on("message", (data) => {
    const message = JSON.parse(data);
    sent.push(message);
    if (message.event === "getGlobalSettings") {
      socket.send(JSON.stringify({ event: "didReceiveGlobalSettings", id: message.id, payload: { settings: globals } }));
    }
    if (message.event === "setGlobalSettings") globals = message.payload;
  });
  await until("the registration", () => sent.some((m) => m.event === "registerPlugin"));
});

after(async () => {
  plugin?.kill();
  app?.kill();
  server?.close();
  await new Promise((resolve) => setTimeout(resolve, 300));
  rmSync(dir, { recursive: true, force: true });
});

test("an unpaired button says so and sends nothing", async () => {
  appear("delay", "k-delay", { operation: "set", seconds: 15 });
  await until("the pair label", () => shown("k-delay").includes("PAIR"));
  press("delay", "k-delay");
  await until("the alert", () => sent.some((m) => m.event === "showAlert" && m.context === "k-delay"));
  assert.equal((await call("GET", "delay")).requestedSeconds, 0);
});

test("pairing is approved in the application and survives in the software's settings", async () => {
  socket.send(JSON.stringify({ event: "propertyInspectorDidAppear", action: `${id}.delay`, context: "k-delay", device: "dev1" }));
  socket.send(JSON.stringify({ event: "sendToPlugin", action: `${id}.delay`, context: "k-delay", payload: { type: "pair" } }));
  const [request] = await until("the request", async () => {
    const list = (await call("GET", "pairing")).requests;
    return list.length && list;
  });
  const code = await until("the code in the inspector", () => sent.find((m) => m.event === "sendToPropertyInspector" && m.payload.type === "code"));
  assert.equal(code.payload.code, request.code);
  await call("POST", `pairing/${request.id}/approve`, { scopes: ["read", "delay", "protect", "window"] });
  await until("the credential", () => globals.token);
  await until("the offline state", () => shown("k-delay").includes("OFFLINE"));
});

test("keys follow the engine and run catalog commands", async () => {
  press("delay", "k-delay");
  await until("the delay", async () => (await call("GET", "delay")).requestedSeconds === 15);
  await until("the key", () => shown("k-delay").startsWith("Set delay|15 s"));

  appear("preset", "k-preset", { preset: "p60" });
  press("preset", "k-preset");
  await until("the preset", async () => (await call("GET", "delay")).requestedSeconds === 60);
  await until("the preset lit", () => shown("k-preset").includes("●"));

  appear("adjust", "d-adjust", { seconds: 5 }, "Encoder");
  socket.send(JSON.stringify({ event: "dialRotate", action: `${id}.adjust`, context: "d-adjust", device: "dev1",
    payload: { settings: { seconds: 5 }, ticks: 2, pressed: false, controller: "Encoder", coordinates: { column: 0, row: 0 } } }));
  await until("the dial", async () => (await call("GET", "delay")).requestedSeconds === 70);
  await until("the dial display", () => sent.some((m) => m.event === "setFeedback" && m.payload.value === "70 s"));
});

test("removing protection needs a hold and the sensitive permission", async () => {
  appear("protection", "k-shield", { operation: "toggle" });
  press("protection", "k-shield");
  await until("protection", async () => (await call("GET", "delay")).protection !== "disabled");
  await until("the key", () => shown("k-shield").includes("ON"));
  assert.ok(!shown("k-shield").includes("PROTECTED"), "shown as protected with nothing enforced");

  // a tap does nothing; holding sends it, and this credential may not
  const alerts = () => sent.filter((m) => m.event === "showAlert" && m.context === "k-shield").length;
  press("protection", "k-shield");
  await until("the tap refused", () => alerts() === 1);
  emit("keyDown", "protection", "k-shield");
  await until("the hold refused", () => alerts() === 2);
  emit("keyUp", "protection", "k-shield");
  assert.notEqual((await call("GET", "delay")).protection, "disabled");

  appear("live", "k-live", {});
  emit("keyDown", "live", "k-live");
  await until("going live refused", () => sent.some((m) => m.event === "showAlert" && m.context === "k-live"));
  assert.ok((await call("GET", "delay")).requestedSeconds > 0);
});

test("a deleted preset is named on the key, and a press changes nothing", async () => {
  const before = (await call("GET", "delay")).requestedSeconds;
  appear("preset", "k-gone", { preset: "removed-id", presetName: "Ranked" });
  await until("the message on the key", () => shown("k-gone").startsWith("Ranked|DELETED"));
  press("preset", "k-gone");
  await until("the alert", () => sent.some((m) => m.event === "showAlert" && m.context === "k-gone"));
  assert.equal((await call("GET", "delay")).requestedSeconds, before);

  appear("preset", "k-new", {});
  await until("an unset key asks for a choice", () => shown("k-new").includes("CHOOSE"));
});

test("the key text is the user's own when given", async () => {
  appear("status", "k-label", { label: "Meu delay", icon: "none", color: "#ffffff" });
  await until("the label", () => shown("k-label").startsWith("Meu delay|"));
});

test("the preset dial chooses by turning and applies by pressing", async () => {
  const dial = (event, payload = {}) => socket.send(JSON.stringify({ event, action: `${id}.preset`, context: "d-preset", device: "dev1",
    payload: { settings: { preset: "p15" }, controller: "Encoder", coordinates: { column: 1, row: 0 }, ...payload } }));
  appear("preset", "d-preset", { preset: "p15" }, "Encoder");
  const display = () => sent.findLast((m) => m.event === "setFeedback" && m.context === "d-preset")?.payload.value;
  await until("the first preset", () => display() === "15 s");
  const before = (await call("GET", "delay")).requestedSeconds;
  dial("dialRotate", { ticks: 1, pressed: false });
  await until("the next preset", () => display() !== "15 s");
  assert.equal((await call("GET", "delay")).requestedSeconds, before, "turning changed the delay");
  // protection is still armed from the test above: a lower preset is refused
  const alerts = () => sent.filter((m) => m.event === "showAlert" && m.context === "d-preset").length;
  dial("dialDown");
  await until("the lower preset refused", () => alerts() === 1);
  assert.equal((await call("GET", "delay")).requestedSeconds, before);

  dial("dialRotate", { ticks: 50, pressed: false });
  await until("the last preset", async () => {
    const { presets } = await call("GET", "integration/state").then((r) => r.state);
    return Number.parseInt(display(), 10) === presets.at(-1).seconds && presets.at(-1).seconds;
  });
  const highest = Number.parseInt(display(), 10);
  assert.ok(highest > before, `no preset above ${before} s`);
  dial("dialDown");
  await until("the preset applied", async () => (await call("GET", "delay")).requestedSeconds === highest);
});

test("revoking the integration stops the plugin at once", async () => {
  const { integrations } = await call("GET", "integrations");
  await call("DELETE", `integrations/${integrations[0].id}`);
  await until("the key to ask for pairing", () => shown("k-shield").includes("PAIR"), 30000);
});
