let fractureStream = null;
let fracturePumpTask = null;
let fractureConfig = null;
let fractureCursorState = null;

function fractureCreateCursorState() {
  let current = null;
  let version = 0;
  let resolveChange = null;
  return {
    get current() { return current; },
    get version() { return version; },
    update(cursor) {
      current = cursor;
      version++;
      const resolve = resolveChange;
      resolveChange = null;
      if (resolve) resolve(version);
    },
    waitForChange(afterVersion) {
      if (version !== afterVersion) return Promise.resolve(version);
      return new Promise((resolve) => { resolveChange = resolve; });
    }
  };
}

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
          maxWidth: 640,
          maxHeight: 480,
          maxFrameRate: message.fps
        }
      }
    });
    fractureConfig = message;
    if (message.captureSource === "tab") fractureCursorState = fractureCreateCursorState();
    return { ok: true };
  } catch (error) {
    return { ok: false, error: `Could not capture the selected source: ${error.message || error}` };
  }
}

async function fractureBeginCapture() {
  if (!fractureStream || !fractureConfig) return { ok: false, error: "The capture has expired." };
  const track = fractureStream.getVideoTracks()[0];
  if (!track) return { ok: false, error: "The selected source has no video track." };
  const { endpoint, sessionToken, fps, fit, captureId } = fractureConfig;
  const headers = { "X-Fracture-Session": sessionToken, "Content-Type": "application/octet-stream" };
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
    () => chrome.runtime.sendMessage({ type: "TAB_ENDED", captureId }).catch(() => {}),
    fractureCursorState
  ).catch((error) => {
    chrome.runtime.sendMessage({ type: "TAB_ERROR", captureId, error: error.message || String(error) }).catch(() => {});
  });
  return { ok: true };
}

async function fractureStopTab() {
  if (fractureStream) {
    fractureStream.getTracks().forEach((track) => track.stop());
    fractureStream = null;
  }
  fractureConfig = null;
  fractureCursorState = null;
  fracturePumpTask = null;
  return { ok: true };
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (message?.target !== "offscreen") return false;
  if (message.type === "CURSOR") {
    if (sender.id !== chrome.runtime.id || fractureConfig?.captureSource !== "tab" ||
        sender.tab?.id !== fractureConfig.tabId) {
      return false;
    }
    const cursor = message.cursor;
    if (cursor?.visible !== true) {
      fractureCursorState?.update(null);
      return false;
    }
    if (![cursor.x, cursor.y, cursor.viewportWidth, cursor.viewportHeight].every(Number.isFinite) ||
        cursor.viewportWidth <= 0 || cursor.viewportHeight <= 0 ||
        cursor.x < 0 || cursor.x > cursor.viewportWidth ||
        cursor.y < 0 || cursor.y > cursor.viewportHeight) {
      return false;
    }
    fractureCursorState?.update(cursor);
    return false;
  }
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
