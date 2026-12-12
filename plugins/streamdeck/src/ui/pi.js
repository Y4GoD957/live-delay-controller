"use strict";

// Property Inspector: the settings of one button, and the pairing shared by all.

const TEXT = {
  pt: {
    pair: "Parear com o Live Delay Controller", advanced: "Avançado", address: "Endereço local", operation: "Ação",
    toggle: "Alternar", enable: "Ativar", set: "Definir duração", on: "Ligar", off: "Desligar (segurar)", show: "Mostrar",
    hide: "Ocultar", compact: "Modo compacto", onTop: "Sempre no topo", navigate: "Abrir página", page: "Página",
    overview: "Visão geral", diagnostics: "Diagnóstico", chat: "Chat", transition: "Tela de transição", settings: "Configurações",
    direction: "Sentido", increase: "Aumentar", decrease: "Diminuir", seconds: "Segundos (0 = padrão do aplicativo)",
    preset: "Preset", choose: "Escolha…", label: "Texto da tecla", icon: "Ícone", iconDefault: "Padrão", iconNone: "Nenhum",
    iconClock: "Relógio", iconShield: "Escudo", iconLive: "Transmissão", iconBookmark: "Marcador", iconWindow: "Janela", iconPulse: "Sinal",
    missingPreset: "O preset desta tecla foi excluído no aplicativo. Escolha outro.",
    missingDestination: "O destino desta tecla foi removido no aplicativo. Escolha outro.",
    oldApp: "Atualize o Live Delay Controller: esta versão não entende o plugin.",
    oldPlugin: "Atualize o plugin: o aplicativo é mais novo que ele.", monitor: "Mostrar", mode: "Estado do delay", destination: "Destino", color: "Cor própria",
    hold: "Voltar ao vivo e desligar a proteção exigem segurar a tecla e a permissão Sensível.",
    online: "Conectado.", offline: "O Live Delay Controller não está respondendo. Abra o aplicativo.",
    unpaired: "Não pareado.", code: "Confira este código no aplicativo, em Configurações > Integrações, e autorize: ",
    failed: "Pareamento não concluído: ",
  },
  en: {
    pair: "Pair with Live Delay Controller", advanced: "Advanced", address: "Local address", operation: "Action",
    toggle: "Toggle", enable: "Turn on", set: "Set duration", on: "Turn on", off: "Turn off (hold)", show: "Show",
    hide: "Hide", compact: "Compact mode", onTop: "Always on top", navigate: "Open page", page: "Page",
    overview: "Overview", diagnostics: "Diagnostics", chat: "Chat", transition: "Transition screen", settings: "Settings",
    direction: "Direction", increase: "Increase", decrease: "Decrease", seconds: "Seconds (0 = application default)",
    preset: "Preset", choose: "Choose…", label: "Key text", icon: "Icon", iconDefault: "Default", iconNone: "None",
    iconClock: "Clock", iconShield: "Shield", iconLive: "Broadcast", iconBookmark: "Bookmark", iconWindow: "Window", iconPulse: "Signal",
    missingPreset: "The preset of this key was deleted in the application. Choose another.",
    missingDestination: "The destination of this key was removed in the application. Choose another.",
    oldApp: "Update Live Delay Controller: this version does not understand the plugin.",
    oldPlugin: "Update the plugin: the application is newer than it.", monitor: "Show", mode: "Delay state", destination: "Destination", color: "Custom color",
    hold: "Returning to live and removing protection need the key held and the Sensitive permission.",
    online: "Connected.", offline: "Live Delay Controller is not answering. Open the application.",
    unpaired: "Not paired.", code: "Check this code in the application, under Settings > Integrations, and approve: ",
    failed: "Pairing did not finish: ",
  },
};

let socket;
let context;
let actionUUID;
let text = TEXT.en;
let settings = {};

const $ = (id) => document.getElementById(id);
const send = (message) => socket.send(JSON.stringify(message));
const toPlugin = (payload) => send({ event: "sendToPlugin", action: actionUUID, context, payload });
const fields = () => [...$("settings").querySelectorAll("[name]")].filter((f) => !f.closest("[hidden]"));

function options(name, list, label) {
  const select = $("settings").querySelector(`select[name=${name}]`);
  if (select.closest("[hidden]")) return; // only the button's own settings are stored
  const option = (value, textContent) => Object.assign(document.createElement("option"), { value, textContent });
  const gone = !!settings[name] && !list.some((item) => item.id === settings[name]);
  // a deleted choice is never replaced by itself: the user picks the next one
  select.replaceChildren(...(gone ? [option("", text.choose)] : []), ...list.map((item) => option(item.id, label(item))));
  select.dataset.gone = gone;
  if (gone) select.value = "";
  else if (settings[name]) select.value = settings[name];
  else if (list.length) {
    settings[name] = list[0].id;
    if (name === "preset") settings.presetName = list[0].name;
    save();
  }
}

function warnMissing() {
  const gone = [...$("settings").querySelectorAll("select[data-gone=true]")].find((s) => !s.closest("[hidden]"));
  $("missing").hidden = !gone;
  if (gone) $("missing").textContent = gone.name === "preset" ? text.missingPreset : text.missingDestination;
}

// what was last received, to name the chosen preset
let presets = [];

function save() {
  send({ event: "setSettings", context, payload: settings });
}

function show(message) {
  if (message.type === "code") {
    $("code").textContent = text.code + message.code;
    $("code").hidden = false;
  } else if (message.type === "failed") {
    $("code").textContent = text.failed + message.message;
    $("code").hidden = false;
  } else if (message.type === "state") {
    $("status").textContent = text[message.link];
    if (message.link === "online") $("code").hidden = true;
    $("address").value = message.address;
    // without the application there is no list to compare with
    if (message.link !== "online") return;
    presets = message.presets;
    options("preset", message.presets, (p) => (p.name ? `${p.name} (${p.seconds} s)` : `${p.seconds} s`));
    options("destination", message.destinations, (d) => d.name);
    warnMissing();
  }
}

// called by the Stream Deck application
window.connectElgatoStreamDeckSocket = (port, uuid, registerEvent, info, actionInfo) => {
  const application = JSON.parse(info).application;
  const action = JSON.parse(actionInfo);
  context = uuid;
  actionUUID = action.action;
  settings = action.payload.settings;
  text = application.language.startsWith("pt") ? TEXT.pt : TEXT.en;
  const kind = actionUUID.split(".").pop();

  for (const node of document.querySelectorAll("[data-t]")) node.textContent = text[node.dataset.t];
  for (const node of document.querySelectorAll("[data-for]")) node.hidden = !node.dataset.for.split(" ").includes(kind);
  for (const field of fields()) {
    if (field.name === "useColor") field.checked = !!settings.color;
    else if (settings[field.name] !== undefined) field.value = settings[field.name];
  }

  $("settings").addEventListener("change", () => {
    for (const field of fields()) {
      if (field.name === "useColor" || field.name === "color") continue;
      // an unchosen list keeps what the key had
      if ((field.name === "preset" || field.name === "destination") && !field.value) continue;
      settings[field.name] = field.value;
      if (field.name === "preset") {
        settings.presetName = presets.find((p) => p.id === field.value)?.name ?? "";
        field.dataset.gone = false;
      }
      if (field.name === "destination") field.dataset.gone = false;
    }
    settings.color = $("settings").elements.useColor.checked ? $("settings").elements.color.value : "";
    warnMissing();
    save();
  });
  $("pair").addEventListener("click", () => toPlugin({ type: "pair" }));
  $("address").addEventListener("change", () => toPlugin({ type: "address", address: $("address").value }));

  socket = new WebSocket(`ws://127.0.0.1:${port}`);
  socket.addEventListener("open", () => {
    send({ event: registerEvent, uuid });
    toPlugin({ type: "hello" });
  });
  socket.addEventListener("message", (event) => {
    const message = JSON.parse(event.data);
    if (message.event === "sendToPropertyInspector") show(message.payload);
  });
};
