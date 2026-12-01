let fractureStream = null;
let fracturePumpTask = null;
let fractureConfig = null;

async function fracturePrepareCapture(message) {
  await fractureStopTab();
  try {
    const chromeMediaSource = message.captureSource === "desktop" ? "desktop" : "tab";
    fractureStream = await navigator.mediaDevices.getUserMedia({
      audio: false,
      video: {
        mandatory: {
          chromeMediaSource,
          chromeMediaSourceId: message.streamId,
          maxWidth: 1280,
          maxHeight: 720,
          maxFrameRate: 30
        }
      }
    });
    fractureConfig = message;
    return { ok: true };
  } catch (error) {
    return { ok: false, error: `Could not capture the selected source: ${error.message || error}` };
  }
}

async function fractureBeginCapture() {
  if (!fractureStream || !fractureConfig) return { ok: false, error: "The capture has expired." };
  const track = fractureStream.getVideoTracks()[0];
  if (!track) return { ok: false, error: "The selected source has no video track." };
  const { endpoint, pairingCode, fps, fit } = fractureConfig;
  const headers = { "X-Fracture-Session": pairingCode, "Content-Type": "application/octet-stream" };
  fracturePumpTask = fracturePump(
    track,
    { fps, fit },
    async (pixels) => {
      const response = await fetch(endpoint + "/frame", {
        method: "POST",
        headers,
        body: pixels,
        cache: "no-store"
      });
      if (!response.ok) {
        const text = (await response.text()).trim();
        throw new Error(text || `The host rejected a frame (HTTP ${response.status}).`);
      }
    },
    (stats) => chrome.runtime.sendMessage({ type: "TAB_PROGRESS", stats }).catch(() => {}),
    () => chrome.runtime.sendMessage({ type: "TAB_ENDED" }).catch(() => {})
  ).catch((error) => {
    chrome.runtime.sendMessage({ type: "TAB_ERROR", error: error.message || String(error) }).catch(() => {});
  });
  return { ok: true };
}

async function fractureStopTab() {
  if (fractureStream) {
    fractureStream.getTracks().forEach((track) => track.stop());
    fractureStream = null;
  }
  fractureConfig = null;
  fracturePumpTask = null;
  return { ok: true };
}

chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
  if (message?.target !== "offscreen") return false;
  if (message.type === "PREPARE_CAPTURE") {
    fracturePrepareCapture(message).then(sendResponse);
    return true;
  }
  if (message.type === "BEGIN_CAPTURE") {
    fractureBeginCapture().then(sendResponse);
    return true;
  }
  if (message.type === "STOP") {
    fractureStopTab().then(sendResponse);
    return true;
  }
  return false;
});
