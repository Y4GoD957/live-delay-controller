"use strict";

// Pairing requests from plugins and tools. Nothing is granted until the user
// compares the code and approves; the sensitive permission is never pre-ticked.

let pairingShown = "";

function pairingCard(pending) {
  const boxes = pending.scopes.map((scope) => element("label", { className: "check" },
    element("input", { type: "checkbox", value: scope, checked: scope !== "sensitive" }),
    element("span", {}, element("strong", { textContent: t("integrations.scope." + scope) }),
      element("span", { className: "muted small", textContent: " — " + t("integrations.scopeText." + scope) }))));
  const approve = button(t("integrations.authorize"), "check", async () => {
    const scopes = boxes.map((b) => b.firstElementChild).filter((i) => i.checked).map((i) => i.value);
    if (!scopes.length) return toast(t("integrations.incomplete"));
    const sensitive = scopes.includes("sensitive");
    if (sensitive && !(await confirmAction(t("integrations.sensitiveWarn"), t("integrations.authorize")))) return;
    if (await act("POST", "pairing/" + pending.id + "/approve", { scopes, confirmSensitive: sensitive })) {
      toast(t("pairing.approved"));
      await checkPairing();
      await loadIntegrations();
    } else toast(actionError);
  }, "primary");
  const refuse = button(t("pairing.refuse"), "x", async () => {
    await act("DELETE", "pairing/" + pending.id);
    await checkPairing();
  });
  return element("div", { className: "alert" }, element("div", { className: "stack tight" },
    element("strong", { textContent: fill("pairing.request", { name: pending.name, type: t("integrations.type." + pending.type) }) }),
    element("span", {}, t("pairing.code") + " ", element("kbd", { textContent: pending.code })),
    ...boxes, element("span", { className: "row" }, approve, refuse)));
}

async function checkPairing() {
  const { requests } = await request("GET", "pairing");
  const key = requests.length ? language + requests.map((r) => r.id).join() : "";
  if (key === pairingShown) return; // keep what the user ticked
  if (requests.length && currentPage !== "settings") toast(t("pairing.waiting"));
  pairingShown = key;
  $("pairing-requests").replaceChildren(...requests.map(pairingCard));
}

setInterval(() => {
  if (!document.hidden && sessionStorage.getItem("token")) checkPairing().catch(() => {});
}, 3000);
