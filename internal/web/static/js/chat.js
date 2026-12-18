"use strict";

// The unified chat: read only, live (not delayed with the video), and every
// author and message is set as text, never as markup.

const CHAT_PLATFORMS = ["youtube", "twitch", "kick", "facebook", "other"];
const hiddenPlatforms = new Set(JSON.parse(localStorage.getItem("chatHidden") || "[]"));
let chatLatest = 0;
let chatPaused = false;
let chatPolling = false;

function chatLine(message) {
  const line = element("li", {},
    element("span", { className: "platform", textContent: t("chat.platform." + message.platform) }),
    element("span", { className: "who", textContent: message.author + ": " }),
    element("span", { textContent: message.text + (message.simulated ? " (" + t("chat.simulated") + ")" : "") }));
  line.dataset.platform = message.platform;
  line.dataset.seq = message.seq;
  line.hidden = hiddenPlatforms.has(message.platform);
  line.firstElementChild.style.color = (settings.chat.colors || {})[message.platform] || "";
  return line;
}

async function readChat() {
  const feed = await request("GET", "chat?after=" + chatLatest);
  if (feed.latest < chatLatest) {
    chatLatest = 0; // the engine restarted
    $("chat-feed").replaceChildren();
    return;
  }
  for (const line of [...$("chat-feed").children]) {
    if (Number(line.dataset.seq) <= feed.cleared) line.remove();
  }
  $("chat-feed").append(...feed.messages.map(chatLine));
  chatLatest = feed.latest;
  if (!chatPaused && feed.messages.length) $("chat-feed").scrollTop = $("chat-feed").scrollHeight;
  $("chat-empty").hidden = $("chat-feed").children.length > 0;
  text("chat-empty", t(feed.enabled ? "chat.empty" : "chat.off"));
  $("chat-simulate").disabled = !feed.enabled;
  const seen = Object.entries(feed.sources);
  $("chat-sources").replaceChildren(...(seen.length ? seen.map(([platform, at]) => element("li", {
    textContent: t("chat.platform." + platform) + " · " + t("chat.lastMessage") + " " + new Date(at).toLocaleTimeString(language),
  })) : [element("li", { className: "muted", textContent: t("chat.noSource") })]));
}

// pollChat never runs twice at once, so a line is not added twice.
async function pollChat() {
  if (!settings || chatPolling) return;
  chatPolling = true;
  try {
    await readChat();
  } finally {
    chatPolling = false;
  }
}

function redrawChat() {
  chatLatest = 0;
  $("chat-feed").replaceChildren();
  return pollChat();
}

let chatBase; // the revision the controls were filled with

function showChatSettings() {
  chatBase = settings.revision;
  const chat = settings.chat;
  $("chat-enabled").checked = chat.enabled;
  $("chat-font").value = chat.fontSize;
  $("chat-history").value = chat.history;
  $("chat-compact").checked = chat.compact;
  $("chat-feed").style.fontSize = chat.fontSize + "px";
  $("chat-feed").classList.toggle("tight", chat.compact);
  $("chat-filters").replaceChildren(...CHAT_PLATFORMS.map((platform) => {
    const box = element("input", { type: "checkbox", checked: !hiddenPlatforms.has(platform) });
    box.onchange = () => {
      if (box.checked) hiddenPlatforms.delete(platform);
      else hiddenPlatforms.add(platform);
      localStorage.setItem("chatHidden", JSON.stringify([...hiddenPlatforms]));
      for (const line of $("chat-feed").children) line.hidden = hiddenPlatforms.has(line.dataset.platform);
    };
    return element("label", { className: "check" }, box, element("span", { textContent: t("chat.platform." + platform) }));
  }));
  $("chat-colors").replaceChildren(...CHAT_PLATFORMS.map((platform) => {
    const color = element("input", { type: "color", value: chat.colors[platform] || "#9ca3af" });
    color.onchange = () => saveChat({ colors: { ...settings.chat.colors, [platform]: color.value } });
    return element("label", { className: "field" }, element("span", { className: "label", textContent: t("chat.platform." + platform) }), color);
  }));
}

async function saveChat(change) {
  if (!(await act("PUT", "settings", { chat: { ...settings.chat, ...change } }, chatBase ?? settings.revision))) toast(actionError);
  await loadPreferences();
  showChatSettings();
  await redrawChat();
}

$("chat-enabled").onchange = () => saveChat({ enabled: $("chat-enabled").checked });
$("chat-compact").onchange = () => saveChat({ compact: $("chat-compact").checked });
$("chat-font").onchange = () => saveChat({ fontSize: Number($("chat-font").value) });
$("chat-history").onchange = () => saveChat({ history: Number($("chat-history").value) });
$("chat-pause").onclick = () => {
  chatPaused = !chatPaused;
  $("chat-pause").setAttribute("aria-pressed", String(chatPaused));
};
$("chat-clear").onclick = () => act("DELETE", "chat").then(() => pollChat()).catch(() => {});
$("chat-simulate").onclick = () => act("POST", "chat/simulate").then((ok) => (ok ? pollChat() : toast(actionError)));
$("chat-popout").onclick = () => {
  // the application opens a window of its own; a browser opens its popup
  if (window.ldcChat) window.ldcChat();
  else if (!window.open(location.pathname + "?popout=1", "ldc-chat", "width=420,height=640")) toast(t("chat.popoutBlocked"));
};

PAGES.chat = {
  async load() {
    await loadPreferences();
    showChatSettings();
    await redrawChat();
    await chatSource();
  },
};

// where the messages come from, and whether that link is up
async function chatSource() {
  const bot = await request("GET", "streamerbot");
  const key = !bot.enabled ? "chat.sourceNone" : bot.status.connected ? "chat.sourceUp" : "chat.sourceDown";
  text("chat-source", t(key));
  $("chat-source").dataset.tone = bot.status.connected ? "good" : bot.enabled ? "warn" : "info";
}

setInterval(() => {
  if (currentPage === "chat" && !document.hidden) chatSource().catch(() => {});
}, 3000);

setInterval(() => {
  // the chat window keeps reading while covered: it may be on screen in a capture
  const own = document.body.classList.contains("popout");
  if (currentPage === "chat" && (own || !document.hidden)) pollChat().catch(() => {});
}, 1000);
