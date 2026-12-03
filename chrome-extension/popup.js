const statusElement = document.getElementById("status");
const sendButton = document.getElementById("send");
const stopButton = document.getElementById("stop");
const fitSelect = document.getElementById("fit");
const replacement = document.getElementById("replacement");
const replaceButton = document.getElementById("replace");
const keepButton = document.getElementById("keep");
let pendingTabId = null;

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
    sendButton.textContent = result.running || result.busy ? "Switch to this tab" : "Send this tab";
    sendButton.disabled = false;
    stopButton.disabled = !result.running;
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
      pendingTabId = tabId;
      replacement.hidden = false;
      keepButton.focus();
      return;
    }
    statusElement.textContent = "Connecting to the TomTom…";
    statusElement.dataset.state = "sharing";
    await refresh();
  } catch (error) {
    await refresh();
    statusElement.textContent = error.message || "Could not start tab sharing.";
    statusElement.dataset.state = "offline";
  }
}

sendButton.addEventListener("click", async () => {
  sendButton.disabled = true;
  try {
    const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
    if (!Number.isInteger(tab?.id)) throw new Error("Could not find the active tab.");
    await sendTab(tab.id);
  } catch (error) {
    statusElement.textContent = error.message || "Could not find the active tab.";
    sendButton.disabled = false;
  }
});

replaceButton.addEventListener("click", () => {
  const tabId = pendingTabId;
  if (tabId === null) return;
  pendingTabId = null;
  replacement.hidden = true;
  sendTab(tabId, true);
});

keepButton.addEventListener("click", async () => {
  pendingTabId = null;
  replacement.hidden = true;
  await refresh();
  sendButton.focus();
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

refresh();
