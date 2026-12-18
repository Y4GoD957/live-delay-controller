"use strict";

const FILE_FIELDS = { "t-background": "image", "t-logo": "logo", "t-audio": "audio" };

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

let transitionBase; // the revision the form was filled with

function showTransition(screen) {
  if (screen.revision) transitionBase = screen.revision; // defaults have none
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
}

function transitionProblem(message) {
  $("t-problem").hidden = !message;
  if (!message) return;
  const known = /no such file|cannot find the (file|path)/i.test(message) ? t("transition.missingFile") : "";
  text("t-problem", known || t("transition.invalid") + " " + message);
}

let previewNumber = 0;

// preview renders what is in the form, saved or not.
async function preview() {
  const number = ++previewNumber;
  try {
    const blob = await request("POST", "transition/preview", transitionBody());
    if (number !== previewNumber) return;
    URL.revokeObjectURL($("t-image").src);
    $("t-image").src = URL.createObjectURL(blob);
    $("t-image").hidden = false;
    transitionProblem("");
  } catch (error) {
    if (number === previewNumber) transitionProblem(error.message);
  }
}

function schedulePreview() {
  clearTimeout(schedulePreview.timer);
  schedulePreview.timer = setTimeout(preview, 400);
}

async function loadTransition() {
  showTransition(await request("GET", "transition"));
  await preview();
}

$("transition-form").addEventListener("input", schedulePreview);
$("transition-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  try {
    transitionBase = (await request("PUT", "transition", transitionBody(), transitionBase)).revision;
    toast(t("saved"));
    await preview();
  } catch (error) {
    transitionProblem(error.message);
  }
});

$("t-reset").onclick = async () => {
  showTransition((await request("GET", "defaults")).transition);
  await preview();
  toast(t("transition.resetDone"));
};

// The native window can open the system's file dialog; it answers by calling
// ldcFilePicked. A plain browser only offers typing the path.
let picking = "";
window.ldcFilePicked = (path) => {
  if (path && picking) {
    $(picking).value = path;
    preview();
  }
  picking = "";
};

for (const [id, kind] of Object.entries(FILE_FIELDS)) {
  const field = $(id).closest(".field");
  const browse = field.querySelector("[data-browse]");
  browse.hidden = !window.ldcPickFile;
  browse.onclick = () => {
    picking = id;
    window.ldcPickFile(kind);
  };
  field.querySelector("[data-clear]").onclick = () => {
    $(id).value = "";
    preview();
  };
}

PAGES.transition = { load: loadTransition };
