"use strict";

// Authorized integrations: the credentials other programs (a control surface, an
// automation tool) use to talk to the engine. The list shows what each may do and
// whether it is actually in use; a credential's token is shown once, when it is
// made or replaced, and the engine keeps only a hash of it.

let integrationInfo = { scopes: [], types: [] };

function integrationState(item) {
  if (item.connected) return "connected";
  return item.lastUsed ? "disconnected" : "authorized";
}

function integrationRow(item) {
  const when = (value) => (value ? new Date(value).toLocaleString(language) : t("integrations.never"));
  const state = integrationState(item);
  const rotate = button(t("integrations.rotate"), "refresh-cw", async () => {
    if (!(await confirmAction(fill("integrations.rotateAsk", { name: item.name }), t("integrations.rotate")))) return;
    const result = await act("POST", "integrations/" + item.id + "/rotate");
    if (result) showCredential(result.token);
    else toast(actionError);
  });
  const revoke = button(t("integrations.revoke"), "trash-2", async () => {
    if (!(await confirmAction(fill("integrations.revokeAsk", { name: item.name }), t("integrations.revoke")))) return;
    if (await act("DELETE", "integrations/" + item.id)) {
      toast(t("integrations.revoked"));
      await loadIntegrations();
    } else toast(actionError);
  }, "danger");
  return element("li", { className: "line" },
    element("div", {},
      element("strong", { textContent: item.name }),
      element("span", { className: "badge", textContent: t("integrations.state." + state) }),
      element("p", { className: "muted small", textContent: t("integrations.type." + item.type) + " · " +
        item.scopes.map((scope) => t("integrations.scope." + scope)).join(", ") }),
      element("p", { className: "muted small", textContent: t("integrations.created") + ": " + when(item.created) +
        " · " + t("integrations.lastUsed") + ": " + when(item.lastUsed) })),
    element("span", { className: "row" }, rotate, revoke));
}

async function loadIntegrations() {
  let body;
  try {
    body = await request("GET", "integrations");
  } catch (error) {
    $("integrations-problem").textContent = error.message;
    $("integrations-problem").hidden = false;
    return;
  }
  integrationInfo = body;
  $("integrations-problem").hidden = !body.problem;
  if (body.problem) $("integrations-problem").textContent = t("integrations.damaged");
  $("integrations-empty").hidden = body.integrations.length > 0;
  $("integrations-list").replaceChildren(...body.integrations.map(integrationRow));
}

function showCredential(token) {
  $("credential-value").value = token;
  $("credential-dialog").showModal();
  $("credential-value").select();
}

$("credential-copy").onclick = () => copyText($("credential-value").value);
$("credential-close").onclick = () => {
  $("credential-value").value = ""; // not kept on the page once it was shown
  $("credential-dialog").close();
  loadIntegrations();
};

$("integration-add").onclick = async () => {
  if (integrationInfo.scopes.length === 0) await loadIntegrations();
  if (integrationInfo.scopes.length === 0) return; // the problem is already shown
  $("integration-name").value = "";
  $("integration-error").hidden = true;
  $("integration-type").replaceChildren(...integrationInfo.types.map((type) =>
    element("option", { value: type, textContent: t("integrations.type." + type) })));
  // nothing is granted unless the user ticks it; the sensitive one is never default
  $("integration-scopes").replaceChildren(...integrationInfo.scopes.map((scope) => element("label", { className: "check" },
    element("input", { type: "checkbox", value: scope, checked: scope === "read" }),
    element("span", {}, element("strong", { textContent: t("integrations.scope." + scope) }),
      element("span", { className: "muted small", textContent: " — " + t("integrations.scopeText." + scope) })))));
  syncSensitiveWarning();
  $("integration-dialog").showModal();
  $("integration-name").focus();
};
$("integration-scopes").addEventListener("change", () => syncSensitiveWarning());
$("integration-cancel").onclick = () => $("integration-dialog").close();

function chosenScopes() {
  return [...$("integration-scopes").querySelectorAll("input:checked")].map((box) => box.value);
}

function syncSensitiveWarning() {
  $("integration-warn").hidden = !chosenScopes().includes("sensitive");
}

$("integration-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const scopes = chosenScopes();
  const name = $("integration-name").value.trim();
  if (!name || scopes.length === 0) {
    $("integration-error").textContent = t("integrations.incomplete");
    $("integration-error").hidden = false;
    return;
  }
  const sensitive = scopes.includes("sensitive");
  // review what is being granted before it is
  const review = fill("integrations.review", { name }) + "\n" + scopes.map((scope) => "• " + t("integrations.scope." + scope)).join("\n");
  $("integration-dialog").close();
  if (!(await confirmAction(review, t("integrations.authorize")))) return;
  const result = await act("POST", "integrations", { name, type: $("integration-type").value, scopes, confirmSensitive: sensitive });
  if (!result) return toast(actionError);
  showCredential(result.token);
});

setInterval(() => {
  if (currentPage === "settings" && !document.hidden) loadIntegrations().catch(() => {});
}, 5000);
