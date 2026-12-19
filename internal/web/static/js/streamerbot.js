"use strict";

// The connection to Streamer.bot: its chat, and actions whose name is a command.

const BOT_SCOPES = ["read", "delay", "protect", "window", "sensitive"];
let botShown = null; // what the form holds, to know what is not saved

function botStatus(status) {
  const node = $("bot-status");
  const key = !status.enabled ? "bot.off" : status.connected ? "bot.connected" : "bot.disconnected";
  text("bot-status", t(key) + (status.connected && status.version ? " (" + status.version + ")" : "") +
    (status.enabled && !status.connected && status.lastError ? " " + status.lastError : ""));
  node.dataset.tone = status.connected ? "good" : status.enabled ? "warn" : "info";
}

async function loadStreamerbot(keepForm) {
  const bot = await request("GET", "streamerbot");
  botStatus(bot.status);
  if (keepForm && botShown) return;
  botShown = bot;
  $("bot-enabled").checked = bot.enabled;
  $("bot-address").value = bot.address;
  $("bot-password").value = "";
  $("bot-password").placeholder = bot.hasPassword ? t("bot.passwordStored") : "";
  $("bot-scopes").replaceChildren(...BOT_SCOPES.map((scope) => element("label", { className: "check" },
    element("input", { type: "checkbox", value: scope, checked: bot.scopes.includes(scope) }),
    element("span", {}, element("strong", { textContent: t("integrations.scope." + scope) }),
      element("span", { className: "muted small", textContent: " — " + t("integrations.scopeText." + scope) })))));
}

$("bot-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const scopes = [...$("bot-scopes").querySelectorAll("input:checked")].map((i) => i.value);
  const sensitive = scopes.includes("sensitive") && !botShown.scopes.includes("sensitive");
  if (sensitive && !(await confirmAction(t("integrations.sensitiveWarn"), t("integrations.authorize")))) return;
  const saved = await act("PUT", "streamerbot", {
    enabled: $("bot-enabled").checked, address: $("bot-address").value.trim(), scopes,
    password: $("bot-password").value, confirmSensitive: sensitive,
  }, botShown.revision);
  $("bot-password").value = "";
  if (!saved) return toast(actionError);
  await loadStreamerbot();
  toast(t("saved"));
});

setInterval(() => {
  if (currentPage === "settings" && !document.hidden && botShown) loadStreamerbot(true).catch(() => {});
}, 2000);

// The Stream Deck plugin that ships with the application.
function deckStatus(key, tone) {
  text("deck-status", t(key));
  $("deck-status").dataset.tone = tone;
  $("deck-status").hidden = false;
}

async function loadStreamDeck() {
  const deck = await request("GET", "streamdeck");
  $("deck-install").disabled = !deck.bundled || !deck.softwareInstalled;
  $("deck-status").hidden = true;
  if (!deck.bundled) deckStatus("deck.notBundled", "info");
  else if (!deck.softwareInstalled) deckStatus("deck.noSoftware", "info");
}

$("deck-install").onclick = async () => {
  if (await act("POST", "streamdeck/install")) deckStatus("deck.opened", "good");
  else toast(actionError);
};
