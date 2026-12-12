// Stream Deck plugin of Live Delay Controller. The buttons show what the engine
// reports, never a flag kept here, and every press goes through the same command
// catalog as the application's own shortcuts.

import streamDeck, { SingletonAction } from "@elgato/streamdeck";

import { Client, loopback } from "./ldc.js";
import { keyImage, MODES, modeOf, seconds } from "./render.js";

const PREFIX = "com.y4god957.livedelaycontroller.";
// removing protection or going live needs the key held, not just touched
export const HOLD_MS = 800;

const client = new Client();
const log = streamDeck.logger;

// describe returns what one button shows for its settings.
function describe(kind, settings) {
  const mode = modeOf(client);
  const look = MODES[mode];
  const state = client.state;
  const view = { title: "", value: "", footer: look.label, color: look.color, accent: settings.color,
    icon: settings.icon === "none" ? "" : settings.icon || kind };
  const delay = state ? seconds(state.requestedSeconds) : "–";

  switch (kind) {
    case "delay": {
      const op = settings.operation || "toggle";
      view.title = { toggle: "Delay", enable: "Delay on", set: "Set delay" }[op] ?? "Delay";
      view.value = op === "set" || (op === "enable" && settings.seconds) ? seconds(settings.seconds || 30) : delay;
      break;
    }
    case "adjust":
      view.title = settings.direction === "decrease" ? "Delay −" : "Delay +";
      view.value = delay;
      break;
    case "preset": {
      const preset = state?.presets.find((p) => p.id === settings.preset);
      view.title = preset?.name || settings.presetName || "Preset";
      view.value = preset ? seconds(preset.seconds) : "–";
      // lit only while the engine holds exactly this preset
      if (preset && state.requestedSeconds === preset.seconds) view.title = "● " + view.title;
      // say what is wrong with the key, and keep the name it had
      if (state && !preset) {
        view.value = settings.preset ? "DELETED" : "CHOOSE";
        view.color = MODES.degraded.color;
      }
      break;
    }
    case "protection": {
      const on = state && state.protection !== "disabled";
      view.title = settings.operation === "off" ? "Unprotect" : "Protect";
      view.value = state ? (on ? "ON" : "OFF") : "–";
      break;
    }
    case "live":
      view.title = "Hold: live";
      view.value = delay;
      break;
    case "window":
      view.title = "Window";
      view.value = { show: "Show", hide: "Hide", toggle: "⇆", compact: "Mini", onTop: "Pin" }[settings.operation || "toggle"] ?? "Open";
      if (settings.operation === "navigate") view.value = { diagnostics: "Diag", chat: "Chat", transition: "Screen", settings: "Setup" }[settings.page] ?? "Home";
      break;
    default: { // status
      const target = settings.target || "mode";
      if (target === "obs") {
        view.title = "OBS";
        view.value = state ? (state.obsVideo ? "Video" : "None") : "–";
      } else if (target === "destination") {
        const destination = state?.destinations.find((d) => d.id === settings.destination);
        view.title = destination?.name || "Destination";
        view.value = destination ? (destination.enabled ? destination.state : "off") : "–";
        if (state && !destination) {
          view.value = settings.destination ? "REMOVED" : "CHOOSE";
          view.color = MODES.degraded.color;
        }
        if (destination?.enabled && destination.state !== "connected") view.color = MODES.degraded.color;
      } else {
        view.title = "Status";
        view.value = delay;
      }
    }
  }
  // the user's own words for the top line
  if (settings.label) view.title = settings.label;
  return view;
}

async function draw(action, kind, settings) {
  const view = describe(kind, settings);
  if (action.isDial() && kind === "preset") {
    const preset = chosen(action.id, settings);
    await action.setFeedback({
      title: preset ? preset.name || "Preset" : view.footer,
      value: preset ? seconds(preset.seconds) : "–",
      indicator: { value: preset ? Math.min(100, Math.round(preset.seconds / 3)) : 0 },
    });
  } else if (action.isDial()) {
    const state = client.state;
    await action.setFeedback({
      title: view.footer,
      value: view.value,
      indicator: { value: state ? Math.min(100, Math.round(state.requestedSeconds / 3)) : 0 },
    });
  } else {
    await action.setImage(keyImage(view));
  }
}

// the preset each preset dial points at, until it is pressed or turned again
const dialChoice = new Map();

function chosen(actionId, settings) {
  const presets = client.state?.presets ?? [];
  const id = dialChoice.get(actionId) ?? settings.preset;
  return presets.find((p) => p.id === id) ?? presets[0];
}

// commandFor is what a press sends, and whether it must be held.
function commandFor(kind, settings) {
  switch (kind) {
    case "delay":
      switch (settings.operation || "toggle") {
        case "enable": return { id: "delay.enable", args: settings.seconds ? { seconds: Number(settings.seconds) } : {} };
        case "set": return { id: "delay.set", args: { seconds: Number(settings.seconds || 30) } };
        default: return { id: "delay.toggle", hold: (client.state?.requestedSeconds ?? 0) > 0 };
      }
    case "adjust":
      return {
        id: settings.direction === "decrease" ? "delay.decrease" : "delay.increase",
        args: settings.seconds ? { seconds: Number(settings.seconds) } : {},
      };
    case "preset":
      return settings.preset ? { id: "delay.preset", args: { preset: settings.preset } } : null;
    case "protection": {
      const on = client.state && client.state.protection !== "disabled";
      const op = settings.operation || "toggle";
      if (op === "off" || (op === "toggle" && on)) return { id: "protection.disable", hold: true };
      return { id: "protection.enable", args: settings.seconds ? { seconds: Number(settings.seconds) } : {} };
    }
    case "live":
      return { id: "delay.live", hold: true };
    case "window": {
      const op = settings.operation || "toggle";
      if (op === "navigate") return { id: "window.navigate", args: { page: settings.page || "overview" } };
      if (op === "compact" || op === "onTop") return { id: `window.${op}`, args: { mode: "toggle" } };
      return { id: `window.${op}` };
    }
    default:
      return null; // a monitor only shows
  }
}

async function run(action, command) {
  try {
    if (client.link !== "online") throw new Error(client.link);
    await client.command(command.id, command.args);
    if (!action.isDial()) await action.showOk();
  } catch (error) {
    log.warn(`${command.id} failed: ${error.message}`);
    await action.showAlert();
  }
}

class LiveDelayAction extends SingletonAction {
  #visible = new Map(); // action id -> { action, settings }
  #held = new Map(); // action id -> timer

  constructor(kind) {
    super();
    this.kind = kind;
    this.manifestId = PREFIX + kind;
    client.onChange(() => this.redraw());
  }

  redraw() {
    for (const { action, settings } of this.#visible.values()) {
      draw(action, this.kind, settings).catch((error) => log.warn(error.message));
    }
  }

  onWillAppear(ev) {
    this.#visible.set(ev.action.id, { action: ev.action, settings: ev.payload.settings });
    return draw(ev.action, this.kind, ev.payload.settings);
  }

  onWillDisappear(ev) {
    this.#release(ev.action.id);
    this.#visible.delete(ev.action.id);
  }

  onDidReceiveSettings(ev) {
    this.#visible.set(ev.action.id, { action: ev.action, settings: ev.payload.settings });
    return draw(ev.action, this.kind, ev.payload.settings);
  }

  #release(id) {
    clearTimeout(this.#held.get(id));
    return this.#held.delete(id);
  }

  onKeyDown(ev) {
    const command = commandFor(this.kind, ev.payload.settings);
    if (!command) return;
    if (!command.hold) return run(ev.action, command);
    this.#held.set(ev.action.id, setTimeout(() => {
      this.#held.delete(ev.action.id);
      run(ev.action, command);
    }, HOLD_MS));
  }

  onKeyUp(ev) {
    // released before the hold completed: nothing was sent, and it says so
    if (this.#release(ev.action.id)) return ev.action.showAlert();
  }

  onDialRotate(ev) {
    if (this.kind === "preset") {
      // turning only chooses; nothing changes until the dial is pressed
      const presets = client.state?.presets ?? [];
      const current = presets.indexOf(chosen(ev.action.id, ev.payload.settings));
      const next = presets[Math.min(presets.length - 1, Math.max(0, current + ev.payload.ticks))];
      if (next) dialChoice.set(ev.action.id, next.id);
      return draw(ev.action, this.kind, ev.payload.settings);
    }
    const step = Math.abs(ev.payload.ticks) * Number(ev.payload.settings.seconds || 5);
    return run(ev.action, { id: ev.payload.ticks > 0 ? "delay.increase" : "delay.decrease", args: { seconds: step } });
  }

  // pressing the dial only ever adds a delay: it cannot take one away by accident
  onDialDown(ev) {
    if (this.kind === "preset") {
      const preset = chosen(ev.action.id, ev.payload.settings);
      return preset ? run(ev.action, { id: "delay.preset", args: { preset: preset.id } }) : ev.action.showAlert();
    }
    return run(ev.action, { id: "delay.enable", args: {} });
  }

  async onSendToPlugin(ev) {
    const message = ev.payload;
    const reply = (payload) => streamDeck.ui.sendToPropertyInspector(payload);
    if (message.type === "hello") return reply(snapshot());
    if (message.type === "address") {
      const stored = await streamDeck.settings.getGlobalSettings();
      // a credential belongs to the engine that issued it
      const next = { address: loopback(message.address), token: stored.address === loopback(message.address) ? stored.token : "" };
      await streamDeck.settings.setGlobalSettings(next);
      client.configure(next);
      return reply(snapshot());
    }
    if (message.type === "pair") {
      try {
        const token = await client.pair("Stream Deck", (code) => reply({ type: "code", code }));
        const next = { address: client.address, token };
        await streamDeck.settings.setGlobalSettings(next);
        client.configure(next);
      } catch (error) {
        return reply({ type: "failed", message: error.message });
      }
    }
  }
}

const snapshot = () => ({
  type: "state",
  link: client.link,
  address: client.address,
  presets: client.state?.presets ?? [],
  destinations: client.state?.destinations ?? [],
});

for (const kind of ["delay", "adjust", "preset", "protection", "live", "window", "status"]) {
  streamDeck.actions.registerAction(new LiveDelayAction(kind));
}
client.onChange(() => streamDeck.ui.sendToPropertyInspector(snapshot()).catch(() => {}));

await streamDeck.connect();
client.configure(await streamDeck.settings.getGlobalSettings());
