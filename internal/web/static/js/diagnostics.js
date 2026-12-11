"use strict";

// The diagnostic centre. Checks run when the page opens or on request; the
// report stays on this computer until the user copies or saves it.

let diagnosisReport = "";

const DIAG_LOOK = {
  ok: ["good", "circle-check"], info: ["info", "info"], warning: ["warn", "triangle-alert"], problem: ["bad", "circle-x"],
};
const DIAG_ORDER = ["problem", "warning", "info", "ok"];

function diagnosisItem(check) {
  const key = "diag." + check.id + "." + check.code;
  const [tone, iconName] = DIAG_LOOK[check.state];
  const state = element("span", { className: "badge" });
  badge(state, tone, iconName, t("diag.state." + check.state));
  const advice = MESSAGES[key + ".fix"] && fill(key + ".fix", check.values || {});
  return element("li", {},
    state,
    element("div", {},
      element("strong", { textContent: t("diag." + check.id) }),
      element("p", { textContent: fill(key, check.values || {}) }),
      advice && element("p", { className: "muted", textContent: advice })));
}

async function loadDiagnosis() {
  $("diag-run").disabled = true;
  try {
    const { checks, report } = await request("GET", "diagnostics");
    diagnosisReport = report;
    checks.sort((a, b) => DIAG_ORDER.indexOf(a.state) - DIAG_ORDER.indexOf(b.state));
    $("diag-list").replaceChildren(...checks.map(diagnosisItem));
    const attention = checks.filter((c) => c.state === "problem" || c.state === "warning").length;
    text("diag-summary", attention ? fill("diag.attention", { count: attention }) : t("diag.allGood"));
    $("diag-report").textContent = report;
  } finally {
    $("diag-run").disabled = false;
  }
}

PAGES.diagnostics = { load: loadDiagnosis };

$("diag-run").onclick = () => loadDiagnosis().catch((error) => toast(error.message));
$("diag-copy").onclick = () => copyText(diagnosisReport);
$("diag-save").onclick = () => {
  const url = URL.createObjectURL(new Blob([diagnosisReport], { type: "text/plain" }));
  element("a", { href: url, download: "live-delay-controller-diagnostics-" + new Date().toISOString().slice(0, 10) + ".txt" }).click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
};
