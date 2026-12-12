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

test("revoking the integration stops the plugin at once", async () => {
  const { integrations } = await call("GET", "integrations");
  await call("DELETE", `integrations/${integrations[0].id}`);
  await until("the key to ask for pairing", () => shown("k-shield").includes("PAIR"), 30000);
});
