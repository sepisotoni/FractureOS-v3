const HOST = "http://127.0.0.1:47832";
const VIDEO_PERMISSION_ORIGINS = ["http://*/*", "https://*/*"];
const TAB_MENU = "fracture-send-tab";
const VIDEO_MENU = "fracture-send-video";
const DESKTOP_MENU = "fracture-send-desktop";

let activeShare = null;
let framePending = false;
let startingShare = false;

async function restoreActiveShare() {
  if (activeShare) return activeShare;
  const saved = await chrome.storage.session.get("activeShare");
  activeShare = saved.activeShare || null;
  return activeShare;
}

async function setActiveShare(share) {
  activeShare = share;
  if (share) await chrome.storage.session.set({ activeShare: share });
  else await chrome.storage.session.remove("activeShare");
}

chrome.runtime.onInstalled.addListener(() => {
  chrome.contextMenus.removeAll(() => {
    chrome.contextMenus.create({
      id: TAB_MENU,
      title: "Send this tab to TomTom",
      contexts: ["page"]
    });
    chrome.contextMenus.create({
      id: VIDEO_MENU,
      title: "Send this video to TomTom",
      contexts: ["video"]
    });
    chrome.contextMenus.create({
      id: DESKTOP_MENU,
      title: "Send screen or window to TomTom",
      contexts: ["page"]
    });
  });
});

function extensionSettings() {
  return chrome.storage.local.get({
    endpoint: HOST,
    pairingCode: "",
    fit: "fit",
    detail: "balanced",
    fps: 15
  });
}

function validEndpoint(endpoint) {
  return endpoint === HOST;
}

async function api(path, method = "GET", body) {
  const settings = await extensionSettings();
  if (!settings.pairingCode || !validEndpoint(settings.endpoint)) {
    throw new Error("Pair the extension with `fracture chrome pair` in its options first.");
  }
  const response = await fetch(settings.endpoint + path, {
    method,
    headers: {
      "X-Fracture-Session": settings.pairingCode,
      ...(body ? { "Content-Type": "application/octet-stream" } : {})
    },
    body,
    cache: "no-store"
  });
  if (!response.ok && response.status !== 204) {
    const text = (await response.text()).trim();
    throw new Error(text || `FractureOS returned HTTP ${response.status}.`);
  }
  return response.status === 204 ? null : response.json();
}

function setBadge(text, title) {
  chrome.action.setBadgeText({ text });
  chrome.action.setTitle({ title });
  if (text) chrome.action.setBadgeBackgroundColor({ color: "#b42318" });
}

async function sharePreflight() {
  const result = await api("/preflight");
  if (result.error) throw new Error(result.error);
  if (result.busy) throw new Error("Screen forwarding is already active. Stop the other share first.");
}

async function startHost(detail) {
  await api(`/start?detail=${encodeURIComponent(detail)}`, "POST");
}

async function ensureOffscreen() {
  if (await chrome.offscreen.hasDocument()) return;
  await chrome.offscreen.createDocument({
    url: "offscreen.html",
    reasons: ["USER_MEDIA"],
    justification: "Capture and scale a user-selected screen, window, or tab for the paired TomTom."
  });
}

async function sendOffscreen(message) {
  return chrome.runtime.sendMessage({ target: "offscreen", ...message });
}

async function startCapture(tabId, streamIdPromise, captureSource = "tab") {
  if (startingShare) throw new Error("A Chrome share is already starting.");
  startingShare = true;
  let hostStarted = false;
  try {
    if (await restoreActiveShare()) throw new Error("A Chrome share is already active.");
    const streamId = await streamIdPromise;
    const settings = await extensionSettings();
    await sharePreflight();
    await ensureOffscreen();
    const prepared = await sendOffscreen({
      type: "PREPARE_CAPTURE",
      streamId,
      tabId,
      captureSource,
      endpoint: settings.endpoint,
      pairingCode: settings.pairingCode,
      fps: settings.fps,
      fit: settings.fit
    });
    if (!prepared?.ok) {
      await chrome.offscreen.closeDocument().catch(() => {});
      throw new Error(prepared?.error || "Could not capture the selected source.");
    }
    if (captureSource === "tab") {
      await chrome.scripting.executeScript({ target: { tabId }, files: ["cursor-content.js"] });
    }
    await startHost(settings.detail);
    hostStarted = true;
    await setActiveShare({ mode: captureSource, tabId });
    const sourceName = captureSource === "desktop" ? "screen or window" : "Chrome tab";
    setBadge("ON", `Forwarding a ${sourceName} to the TomTom`);
    const started = await sendOffscreen({ type: "BEGIN_CAPTURE" });
    if (!started?.ok) throw new Error(started?.error || "Could not start sending capture frames.");
  } catch (error) {
    await sendOffscreen({ type: "STOP" }).catch(() => {});
    if (captureSource === "tab") {
      await chrome.tabs.sendMessage(tabId, { type: "STOP_CURSOR" }).catch(() => {});
    }
    if (await chrome.offscreen.hasDocument()) {
      await chrome.offscreen.closeDocument().catch(() => {});
    }
    if (hostStarted) {
      await api("/stop", "POST").catch(() => {});
      await setActiveShare(null);
      setBadge("", "Send to TomTom");
    }
    throw error;
  } finally {
    startingShare = false;
  }
}

function startDesktopCapture(tabId) {
  const streamIdPromise = new Promise((resolve) => {
    chrome.desktopCapture.chooseDesktopMedia(["screen", "window"], tabId, resolve);
  }).then((streamId) => {
    if (!streamId) throw new Error("Screen or window selection was cancelled.");
    return streamId;
  });
  return startCapture(tabId, streamIdPromise, "desktop");
}

async function installVideoCapture() {
  const granted = await chrome.permissions.contains({ origins: VIDEO_PERMISSION_ORIGINS });
  if (!granted) {
    throw new Error("Enable optional video-page access in the extension options before using the video menu.");
  }
  const registered = await chrome.scripting.getRegisteredContentScripts({ ids: ["fracture-video-capture"] });
  if (!registered.length) {
    await chrome.scripting.registerContentScripts([{
      id: "fracture-video-capture",
      matches: VIDEO_PERMISSION_ORIGINS,
      allFrames: true,
      runAt: "document_start",
      persistAcrossSessions: true,
      js: ["capture-core.js", "video-content.js"]
    }]);
  }
}

async function startVideo(tabId, frameId, srcUrl) {
  if (startingShare) throw new Error("A Chrome share is already starting.");
  startingShare = true;
  let hostStarted = false;
  try {
    if (await restoreActiveShare()) throw new Error("A Chrome share is already active.");
    await installVideoCapture();
    await chrome.scripting.executeScript({
      target: { tabId, frameIds: [frameId] },
      files: ["capture-core.js", "video-content.js"]
    });
    const settings = await extensionSettings();
    await sharePreflight();
    const prepared = await chrome.tabs.sendMessage(tabId, { type: "PREPARE_VIDEO", srcUrl }, { frameId });
    if (!prepared?.ok) throw new Error(prepared?.error || "Right-click a video element to send it.");
    await startHost(settings.detail);
    hostStarted = true;
    await setActiveShare({ mode: "video", tabId, frameId });
    setBadge("ON", "Forwarding a Chrome video to the TomTom");
    const started = await chrome.tabs.sendMessage(tabId, {
      type: "BEGIN_VIDEO",
      fps: Math.min(15, Math.max(5, Number(settings.fps) || 15)),
      fit: settings.fit
    }, { frameId });
    if (!started?.ok) throw new Error(started?.error || "Could not start capturing the video.");
  } catch (error) {
    await chrome.tabs.sendMessage(tabId, { type: "STOP_VIDEO" }, { frameId }).catch(() => {});
    if (hostStarted) {
      await api("/stop", "POST").catch(() => {});
      await setActiveShare(null);
      setBadge("", "Send to TomTom");
    }
    throw error;
  } finally {
    startingShare = false;
  }
}

async function stopShare() {
  const share = await restoreActiveShare();
  await setActiveShare(null);
  framePending = false;
  if (share?.mode === "video") {
    await chrome.tabs.sendMessage(share.tabId, { type: "STOP_VIDEO" }, { frameId: share.frameId }).catch(() => {});
  } else if (share?.mode === "tab") {
    await chrome.tabs.sendMessage(share.tabId, { type: "STOP_CURSOR" }).catch(() => {});
  }
  if (await chrome.offscreen.hasDocument()) {
    await sendOffscreen({ type: "STOP" }).catch(() => {});
    await chrome.offscreen.closeDocument().catch(() => {});
  }
  await api("/stop", "POST").catch(() => {});
  setBadge("", "Send to TomTom");
  return { ok: true };
}

async function status() {
  try {
    const result = await api("/stats");
    let busy = false;
    if (result.running) {
      await restoreActiveShare();
      setBadge("ON", "Forwarding to the TomTom");
    } else {
      await setActiveShare(null);
      const availability = await api("/preflight");
      if (availability.error) throw new Error(availability.error);
      busy = Boolean(availability.busy);
      setBadge(busy ? "BUSY" : "", busy ? "Another screen share is active" : "Send to TomTom");
    }
    return { ok: true, ...result, busy };
  } catch (error) {
    return { ok: false, error: error.message };
  }
}

chrome.contextMenus.onClicked.addListener((info, tab) => {
  if (!tab?.id) return;
  let start;
  try {
    switch (info.menuItemId) {
      case TAB_MENU:
        start = startCapture(tab.id, chrome.tabCapture.getMediaStreamId({ targetTabId: tab.id }));
        break;
      case VIDEO_MENU:
        start = startVideo(tab.id, info.frameId || 0, info.srcUrl);
        break;
      case DESKTOP_MENU:
        start = startDesktopCapture(tab.id);
        break;
      default:
        return;
    }
  } catch (error) {
    setBadge("!", error.message || "Could not start sharing.");
    return;
  }
  start.catch((error) => {
    setBadge("!", error.message);
  });
});

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (message?.target === "offscreen") return false;
  if (message?.type === "GET_STATUS") {
    status().then(sendResponse);
    return true;
  }
  if (message?.type === "TEST_CONNECTION" && sender.id === chrome.runtime.id) {
    sharePreflight().then(() => sendResponse({ ok: true }), (error) => sendResponse({ ok: false, error: error.message }));
    return true;
  }
  if (message?.type === "START_TAB" && sender.id === chrome.runtime.id) {
    startCapture(message.tabId, Promise.resolve(message.streamId))
      .then(() => sendResponse({ ok: true }), (error) => sendResponse({ ok: false, error: error.message }));
    return true;
  }
  if (message?.type === "STOP" && sender.id === chrome.runtime.id) {
    stopShare().then(sendResponse);
    return true;
  }
  if (message?.type === "STOP_VIDEO" && sender.id === chrome.runtime.id && activeShare?.mode === "video") {
    stopShare().then(sendResponse);
    return true;
  }
  if (message?.type === "VIDEO_ENDED" && sender.id === chrome.runtime.id &&
      sender.tab?.id === activeShare?.tabId && activeShare.mode === "video") {
    stopShare();
    return false;
  }
  if (message?.type === "TAB_ENDED" && sender.id === chrome.runtime.id &&
      ["tab", "desktop"].includes(activeShare?.mode)) {
    stopShare();
    return false;
  }
  if (message?.type === "TAB_ERROR" && sender.id === chrome.runtime.id &&
      ["tab", "desktop"].includes(activeShare?.mode)) {
    stopShare().then(() => setBadge("!", message.error || "Tab capture failed."));
    return false;
  }
  return false;
});

chrome.runtime.onConnect.addListener((port) => {
  if (port.name !== "video-capture" || port.sender?.id !== chrome.runtime.id) return;
  port.onMessage.addListener(async (message) => {
    if (message?.type === "VIDEO_ERROR" && activeShare?.mode === "video") {
      stopShare().then(() => setBadge("!", message.error || "Video capture failed."));
      return;
    }
    if (message?.type !== "FRAME" || activeShare?.mode !== "video" || framePending) return;
    if (typeof message.data !== "string" || message.data.length > 220000) {
      port.postMessage({ type: "FRAME_RESULT", ok: false, error: "Invalid video frame size." });
      return;
    }
    framePending = true;
    try {
      const binary = atob(message.data);
      const frame = new Uint8Array(binary.length);
      for (let i = 0; i < binary.length; i++) frame[i] = binary.charCodeAt(i);
      if (frame.byteLength !== 320 * 240 * 2) throw new Error("Invalid video frame dimensions.");
      await api("/frame", "POST", frame);
      port.postMessage({ type: "FRAME_RESULT", ok: true });
    } catch (error) {
      port.postMessage({ type: "FRAME_RESULT", ok: false, error: error.message });
      stopShare();
    } finally {
      framePending = false;
    }
  });
  port.onDisconnect.addListener(() => {
    if (activeShare?.mode === "video") stopShare();
  });
});
