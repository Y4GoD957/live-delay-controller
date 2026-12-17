"use strict";

// The stream sniping protection page. "Enforced" is only filled in while the
// engine reports the protection as complete.

PAGES.protection = {
  render({ delay, buffer }) {
    const armed = delay.protection !== "disabled";
    const enforced = delay.protection === "protected" || delay.protection === "degraded";
    const input = $("pr-seconds");
    input.max = delay.maxSeconds;
    if (!input.value) input.value = delay.protectionSeconds;

    text("pr-minimum", armed ? seconds(delay.requestedSeconds) : "–");
    text("pr-enforced", enforced ? seconds(delay.appliedSeconds) : t("protection.notEnforced"));
    text("pr-buffer", buffer.seconds > 0 ? seconds(buffer.seconds) : "–");
    text("pr-progress", !armed ? "–" : delay.progress < 1 ? Math.round(delay.progress * 100) + " %"
      : t(enforced ? "protection.complete" : "protection.waiting"));
    text("pr-screen", delay.covering ? t("protection.screenOn")
      : /no transition screen/.test(delay.warning || "") ? t("protection.screenMissing") : t("protection.screenReady"));

    $("pr-on").disabled = armed && Number(input.value) === delay.requestedSeconds;
    text($("pr-on").lastElementChild, t(armed ? "protection.change" : "protection.activate"));
    $("pr-off").disabled = !armed;
  },
};

$("pr-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const value = Number($("pr-seconds").value);
  if (protectedNow() && value < status.delay.requestedSeconds) {
    if (await confirmAction(fill("confirm.lower", { delay: seconds(value) }), t("action.apply"))) {
      await act("POST", "protection/change", { seconds: value, confirm: true });
    }
    return;
  }
  await act("POST", "protection/enable", { seconds: value });
});
$("pr-off").onclick = async () => {
  if (await confirmAction(t("confirm.unprotect"), t("action.unprotect"))) await act("POST", "protection/disable");
};
