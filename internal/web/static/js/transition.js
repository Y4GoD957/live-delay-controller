"use strict";

const transitionBody = () => ({
  text: $("t-text").value,
  backgroundColor: $("t-color").value,
  logoPath: $("t-logo").value.trim(),
  textColor: $("t-ink").value,
  textSize: Number($("t-size").value),
  textAlign: $("t-align").value,
  imagePath: $("t-background").value.trim(),
  audioPath: $("t-audio").value.trim(),
  countdown: $("t-countdown").checked,
  startup: $("t-startup").checked,
});

async function preview() {
  const blob = await act("POST", "transition/preview", transitionBody());
  if (!blob) return;
  URL.revokeObjectURL($("t-image").src);
  $("t-image").src = URL.createObjectURL(blob);
  $("t-image").hidden = false;
}

async function loadTransition() {
  const screen = await request("GET", "transition");
  $("t-text").value = screen.text;
  $("t-color").value = screen.backgroundColor;
  $("t-logo").value = screen.logoPath;
  $("t-ink").value = screen.textColor;
  $("t-size").value = screen.textSize;
  $("t-align").value = screen.textAlign;
  $("t-background").value = screen.imagePath;
  $("t-audio").value = screen.audioPath;
  $("t-countdown").checked = screen.countdown;
  $("t-startup").checked = screen.startup;
  await preview();
}

$("t-preview").onclick = preview;
$("transition-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (await act("PUT", "transition", transitionBody())) {
    toast(t("saved"));
    await preview();
  }
});

PAGES.transition = { load: loadTransition };
