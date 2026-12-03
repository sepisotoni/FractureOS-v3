const app = document.getElementById("app");
const controls = document.getElementById("controls");
const statusElement = document.getElementById("status-text");
const sendButton = document.getElementById("send");
const stopButton = document.getElementById("stop");
const fitInputs = [...document.querySelectorAll('input[name="fit"]')];
const setFit = (v) => fitInputs.forEach((i) => { i.checked = i.value === v; });
const getFit = () => fitInputs.find((i) => i.checked)?.value || "fit";
const setState = (s) => { app.dataset.state = s; };
const replacement = document.getElementById("replacement");
const replaceButton = document.getElementById("replace");
const keepButton = document.getElementById("keep");
const replacementTitle = document.getElementById("replacement-title");
const replacementMessage = document.getElementById("replacement-message");
const nowBox = document.getElementById("now-box");
const nowSource = document.getElementById("now-source");
const sourceNames = { tab: "this tab", desktop: "a screen or window", video: "this video" };
let pendingReplacement = null;

function showSheet({ title, message, source, confirming }) {
  replacementTitle.textContent = title;
  replacementMessage.textContent = message;
  if (nowBox) nowBox.hidden = !source;
  if (nowSource) nowSource.textContent = source ? source[0].toUpperCase() + source.slice(1) : "";
  replaceButton.hidden = !confirming;
  keepButton.textContent = confirming ? (keepButton.dataset.label || "Cancel") : "Close";
  controls.hidden = true;
  replacement.hidden = false;
  keepButton.focus();
}

function showControls() {
  replacement.hidden = true;
  controls.hidden = false;
}

function focusControls() {
  (sendButton.disabled ? document.getElementById("options") : sendButton).focus();
}

function showProblem(message) {
  statusElement.textContent = message;
  setState("error");
  if (!pendingReplacement) showSheet({ title: "Couldn\u2019t send to the TomTom", message, confirming: false });
}

function showReplacement(request) {
  pendingReplacement = request;
  showSheet({
    title: "The TomTom is currently occupied",
    message: `The device you\u2019re streaming to is already showing something. Replace it to stop that and send ${sourceNames[request.mode] || "this"} instead.`,
    source: sourceNames[request.mode] || "this",
    confirming: true
  });
}

async function refresh() {
  try {
    const saved = await chrome.storage.local.get({ fit: "fit" });
    setFit(saved.fit);
    const result = await chrome.runtime.sendMessage({ type: "GET_STATUS" });
    setState(result?.state || "offline");
    if (!result?.ok) {
      statusElement.textContent = result?.error || "Could not read FractureOS status.";
      sendButton.disabled = true;
      stopButton.disabled = true;
      return;
    }
    statusElement.textContent = result.running
      ? `${result.message || "Forwarding"} · ${Number(result.mirror?.fps || 0).toFixed(1)} device FPS`
      : result.busy
        ? "In use by another share"
        : result.message || "Ready to send";
    sendButton.textContent = result.running || result.busy ? "Send this tab instead" : "Send this tab";
    sendButton.disabled = Boolean(pendingReplacement);
    stopButton.disabled = Boolean(pendingReplacement) || !result.running;
    if (result.state === "error" && result.message) showProblem(result.message);
  } catch (error) {
    setState("offline");
    statusElement.textContent = error.message || "Could not check the FractureOS connection.";
    sendButton.disabled = true;
    stopButton.disabled = true;
  }
}

fitInputs.forEach((i) => i.addEventListener("change", async () => {
  try {
    await chrome.storage.local.set({ fit: getFit() });
  } catch (error) {
    statusElement.textContent = `Could not save picture scaling: ${error.message || error}`;
  }
}));

async function sendTab(tabId, confirmed = false) {
  sendButton.disabled = true;
  stopButton.disabled = true;
  try {
    const result = await chrome.runtime.sendMessage({ type: "START_TAB", tabId, confirmed });
    if (!result?.ok) throw new Error(result?.error || "Could not start tab sharing.");
    if (result.confirmation) {
      showReplacement({ tabId, mode: "tab" });
      return;
    }
    statusElement.textContent = "Connecting to the TomTom…";
    setState("sharing");
    await refresh();
  } catch (error) {
    await refresh();
    showProblem(error.message || "Could not start tab sharing.");
  }
}

sendButton.addEventListener("click", async () => {
  sendButton.disabled = true;
  try {
    const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
    if (!Number.isInteger(tab?.id)) throw new Error("Could not find the active tab.");
    await sendTab(tab.id);
  } catch (error) {
    sendButton.disabled = false;
    showProblem(error.message || "Could not find the active tab.");
  }
});

async function resolveReplacement(confirmed) {
  const request = pendingReplacement;
  if (!request) {
    showControls();
    focusControls();
    return;
  }
  pendingReplacement = null;
  showControls();
  if (confirmed && !request.id) {
    await sendTab(request.tabId, true);
    return;
  }
  try {
    if (request.id) {
      const result = await chrome.runtime.sendMessage({
        type: confirmed ? "CONFIRM_OVERRIDE" : "CANCEL_OVERRIDE",
        id: request.id
      });
      if (!result?.ok) throw new Error(result?.error || "Could not switch the TomTom stream.");
    }
    await refresh();
    if (!confirmed && replacement.hidden) focusControls();
  } catch (error) {
    await refresh();
    showProblem(error.message || "Could not switch the TomTom stream.");
  }
}

replaceButton.addEventListener("click", () => resolveReplacement(true));
keepButton.addEventListener("click", () => resolveReplacement(false));
replacement.addEventListener("keydown", (event) => {
  if (event.key === "Escape") {
    event.preventDefault();
    resolveReplacement(false);
  }
});

stopButton.addEventListener("click", async () => {
  stopButton.disabled = true;
  try {
    const result = await chrome.runtime.sendMessage({ type: "STOP" });
    if (!result?.ok) throw new Error(result?.error || "Could not stop the share.");
    await refresh();
  } catch (error) {
    stopButton.disabled = false;
    showProblem(error.message || "Could not stop the share.");
  }
});

document.getElementById("options").addEventListener("click", (event) => {
  event.preventDefault();
  chrome.runtime.openOptionsPage();
});

async function loadPopup() {
  try {
    const result = await chrome.runtime.sendMessage({ type: "GET_OVERRIDE_PROMPT" });
    if (result?.prompt) showReplacement(result.prompt);
  } finally {
    await refresh();
  }
}

loadPopup().catch((error) => {
  showProblem(error.message || "Could not check the pending share.");
});
