const controls = document.getElementById("controls");
const statusElement = document.getElementById("status");
const sendButton = document.getElementById("send");
const stopButton = document.getElementById("stop");
const fitSelect = document.getElementById("fit");
const replacement = document.getElementById("replacement");
const replaceButton = document.getElementById("replace");
const keepButton = document.getElementById("keep");
const replacementTitle = document.getElementById("replacement-title");
const replacementMessage = document.getElementById("replacement-message");
const sourceNames = { tab: "this tab", desktop: "a screen or window", video: "this video" };
let pendingReplacement = null;

function showWarning(title, message, confirming) {
  replacementTitle.textContent = title;
  replacementMessage.textContent = message;
  keepButton.textContent = confirming ? "Keep sharing" : "Back";
  replaceButton.hidden = !confirming;
  controls.hidden = true;
  replacement.hidden = false;
  keepButton.focus();
}

function showControls() {
  replacement.hidden = true;
  controls.hidden = false;
}

function showProblem(message) {
  statusElement.textContent = message;
  statusElement.dataset.state = "error";
  if (!pendingReplacement) showWarning("Sharing issue", message, false);
}

function showReplacement(request) {
  pendingReplacement = request;
  showWarning(
    "Replace the current share?",
    `This will stop what’s playing on the TomTom and send ${sourceNames[request.mode]}.`,
    true
  );
}

async function refresh() {
  try {
    const saved = await chrome.storage.local.get({ fit: "fit" });
    fitSelect.value = saved.fit;
    const result = await chrome.runtime.sendMessage({ type: "GET_STATUS" });
    statusElement.dataset.state = result?.state || "offline";
    if (!result?.ok) {
      statusElement.textContent = result?.error || "Could not read FractureOS status.";
      sendButton.disabled = true;
      stopButton.disabled = true;
      return;
    }
    statusElement.textContent = result.running
      ? `${result.message || "Forwarding"} · ${Number(result.mirror?.fps || 0).toFixed(1)} device FPS`
      : result.busy
        ? "The TomTom is occupied. Send this tab to review a warning before switching."
        : result.message || "Connected · ready to share";
    if (result.state === "error" && result.message) showProblem(result.message);
    sendButton.textContent = result.running || result.busy ? "Switch to this tab" : "Send this tab";
    sendButton.disabled = Boolean(pendingReplacement);
    stopButton.disabled = Boolean(pendingReplacement) || !result.running;
  } catch (error) {
    statusElement.dataset.state = "offline";
    statusElement.textContent = error.message || "Could not check the FractureOS connection.";
    sendButton.disabled = true;
    stopButton.disabled = true;
  }
}

fitSelect.addEventListener("change", async () => {
  try {
    await chrome.storage.local.set({ fit: fitSelect.value });
  } catch (error) {
    statusElement.textContent = `Could not save picture scaling: ${error.message || error}`;
  }
});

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
    statusElement.dataset.state = "sharing";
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
    (sendButton.disabled ? document.getElementById("options") : sendButton).focus();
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
    if (!confirmed) sendButton.focus();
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
    if (!result?.ok) statusElement.textContent = result?.error || "Could not stop the share.";
    await refresh();
  } catch (error) {
    statusElement.textContent = error.message || "Could not stop the share.";
    statusElement.dataset.state = "offline";
    stopButton.disabled = false;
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
  statusElement.textContent = error.message || "Could not check the pending share.";
});
