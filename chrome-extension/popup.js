const statusElement = document.getElementById("status");
const sendButton = document.getElementById("send");
const stopButton = document.getElementById("stop");
const fitSelect = document.getElementById("fit");

async function refresh() {
  const saved = await chrome.storage.local.get({ fit: "fit" });
  fitSelect.value = saved.fit;
  const result = await chrome.runtime.sendMessage({ type: "GET_STATUS" });
  if (!result?.ok) {
    statusElement.textContent = result?.error || "Could not read FractureOS status.";
    sendButton.disabled = true;
    stopButton.disabled = true;
    return;
  }
  statusElement.textContent = result.running
    ? `${result.message || "Forwarding"} · ${Number(result.mirror?.fps || 0).toFixed(1)} device FPS`
    : result.busy
      ? "Busy · another screen share is active"
      : result.message || "Connected · idle";
  sendButton.disabled = Boolean(result.running || result.busy);
  stopButton.disabled = !result.running;
}

fitSelect.addEventListener("change", () => {
  chrome.storage.local.set({ fit: fitSelect.value });
});

sendButton.addEventListener("click", async () => {
  sendButton.disabled = true;
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  if (!tab?.id) {
    statusElement.textContent = "Could not find the active tab.";
    sendButton.disabled = false;
    return;
  }
  try {
    const streamId = await chrome.tabCapture.getMediaStreamId({ targetTabId: tab.id });
    const result = await chrome.runtime.sendMessage({ type: "START_TAB", tabId: tab.id, streamId });
    if (!result?.ok) throw new Error(result?.error || "Could not start tab sharing.");
    statusElement.textContent = "Connecting to the TomTom…";
    await refresh();
  } catch (error) {
    statusElement.textContent = error.message || String(error);
    sendButton.disabled = false;
  }
});

stopButton.addEventListener("click", async () => {
  stopButton.disabled = true;
  const result = await chrome.runtime.sendMessage({ type: "STOP" });
  if (!result?.ok) statusElement.textContent = result?.error || "Could not stop the share.";
  await refresh();
});

document.getElementById("options").addEventListener("click", (event) => {
  event.preventDefault();
  chrome.runtime.openOptionsPage();
});

refresh();
