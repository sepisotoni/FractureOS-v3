const HOST = "http://127.0.0.1:47832";
const VIDEO_PERMISSION_ORIGINS = ["http://*/*", "https://*/*"];
const TAB_MENU = "fracture-send-tab";
const VIDEO_MENU = "fracture-send-video";
const DESKTOP_MENU = "fracture-send-desktop";
const MENU_REPLACEMENT_KEY = "menuReplacement";
const MENU_REPLACEMENT_TTL = 2 * 60 * 1000;

let activeShare = null;
let framePending = false;
let startingShare = false;
let toolbarLoading = null;
const TOOLBAR_ICONS = { 16: "icons/fracture-16.png", 48: "icons/fracture-48.png" };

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
    sessionToken: "",
    pairingCode: "",
    fit: "fit",
    detail: "balanced",
    fps: 15,
    includeCaptions: false
  }).then(async (saved) => {
    if (!saved.sessionToken && /^[0-9a-f]{64}$/.test(saved.pairingCode)) {
      saved.sessionToken = saved.pairingCode;
      await chrome.storage.local.set({ sessionToken: saved.sessionToken });
      await chrome.storage.local.remove("pairingCode");
    }
    return saved;
  });
}

function extensionError(error, status = 0) {
  const message = error?.message || String(error);
  if (status === 401) return "This extension is not paired or its access was revoked. Open FractureOS > Forwarding > Chrome extension pairing to create a new code, then pair again.";
  if (status === 403) return "The browser blocked this extension request. Reload the extension from chrome://extensions and try again.";
  if (status === 409) return message || "Another screen share is already active. Stop it before starting a new share.";
  if (/pairing code|pairing was revoked|unauthorized/i.test(message)) {
    return "Pairing was rejected or revoked. Open FractureOS > Forwarding > Chrome extension pairing, generate a fresh code, and pair again.";
  }
  if (/could not check the hub/i.test(message)) {
    return "The Windows app is running but cannot reach the TomTom hub. Check the connection on FractureOS > Settings.";
  }
  if (/failed to fetch|networkerror|load failed|connection refused/i.test(message)) {
    return "Could not reach the local FractureOS connection. Keep the Windows app open and allow local-network access if your browser asks.";
  }
  return message;
}

async function api(path, method = "GET", body, signal) {
  const settings = await extensionSettings();
  const publicPath = path === "/health";
  if (!publicPath && !settings.sessionToken) {
    throw new Error("Pair this extension in its Pairing and settings page using a code from FractureOS > Forwarding > Chrome extension pairing.");
  }
  let response;
  try {
    response = await fetch(HOST + path, {
      method,
      headers: {
        ...(settings.sessionToken ? { "X-Fracture-Session": settings.sessionToken } : {}),
        ...(body ? { "Content-Type": path === "/frame" ? "application/octet-stream" : "application/json" } : {})
      },
      body,
      signal,
      cache: "no-store"
    });
  } catch (error) {
    throw new Error(extensionError(error));
  }
  if (!response.ok && response.status !== 204) {
    const text = (await response.text()).trim();
    const error = new Error(extensionError(new Error(text || `FractureOS returned HTTP ${response.status}.`), response.status));
    error.status = response.status;
    throw error;
  }
  if (response.status === 204) return null;
  try {
    return await response.json();
  } catch {
    throw new Error("The local FractureOS host returned an invalid response. Confirm the Windows app is running and retry.");
  }
}

function stopToolbarLoading() {
  if (!toolbarLoading) return;
  toolbarLoading = null;
  chrome.action.setIcon({ path: TOOLBAR_ICONS }).catch(() => {});
}

function beginToolbarLoading() {
  if (!chrome.action.setIcon || typeof OffscreenCanvas === "undefined") return;
  const state = { readyTitle: "", deadline: Date.now() + 15000 };
  toolbarLoading = state;
  setBadge("", "Connecting to the TomTom…");
  animateToolbar(state).catch(() => {
    if (toolbarLoading !== state) return;
    stopToolbarLoading();
    if (state.readyTitle) setBadge("ON", state.readyTitle);
  });
}

async function animateToolbar(state) {
  const response = await fetch(chrome.runtime.getURL(TOOLBAR_ICONS[48]));
  const logo = await createImageBitmap(await response.blob());
  const sizes = [16, 32];
  const contexts = sizes.map((size) => new OffscreenCanvas(size, size).getContext("2d"));
  let angle = -Math.PI / 2;
  let nextCheck = 0;
  let report;
  try {
    while (toolbarLoading === state && Date.now() < state.deadline) {
      if (state.readyTitle && Date.now() >= nextCheck) {
        nextCheck = Date.now() + 650;
        report = await api("/stats", "GET", undefined, AbortSignal.timeout(1000)).catch(() => null);
        if (report?.live || (report && !report.running)) break;
        if (toolbarLoading !== state) return;
      }
      const imageData = {};
      sizes.forEach((size, index) => {
        const ctx = contexts[index];
        const scale = size / 16;
        ctx.setTransform(scale, 0, 0, scale, 0, 0);
        ctx.clearRect(0, 0, 16, 16);
        ctx.drawImage(logo, 3, 3, 10, 10);
        ctx.beginPath();
        ctx.arc(8, 8, 7, angle, angle + Math.PI * 1.35);
        ctx.lineWidth = 1.5;
        ctx.lineCap = "round";
        ctx.strokeStyle = "#36d6ce";
        ctx.stroke();
        imageData[size] = ctx.getImageData(0, 0, size, size);
      });
      await chrome.action.setIcon({ imageData });
      angle += Math.PI / 4;
      await new Promise((resolve) => setTimeout(resolve, 115));
    }
    if (toolbarLoading === state) {
      stopToolbarLoading();
      if (report && !report.running) setBadge("!", report.message || "Could not start forwarding");
      else if (state.readyTitle) setBadge("ON", state.readyTitle);
    }
  } finally {
    logo.close();
  }
}

function setBadge(text, title) {
  if (toolbarLoading && text === "ON") {
    toolbarLoading.readyTitle = title;
    return;
  }
  chrome.action.setBadgeText({ text });
  chrome.action.setTitle({ title });
  if (text) chrome.action.setBadgeBackgroundColor({ color: "#b42318" });
}

async function setShareError(error) {
  stopToolbarLoading();
  const message = extensionError(error);
  await chrome.storage.session.set({ shareError: message });
  setBadge("!", message);
}

async function sharePreflight() {
  const result = await api("/preflight");
  if (result.error) throw new Error(result.error);
  return Boolean(result.busy);
}

async function openOverridePrompt(share) {
  await chrome.storage.session.set({
    [MENU_REPLACEMENT_KEY]: { ...share, id: crypto.randomUUID(), expires: Date.now() + MENU_REPLACEMENT_TTL }
  });
  setBadge("SWAP", "Open Send to TomTom to confirm the replacement");
  try {
    await chrome.action.openPopup?.();
  } catch {
    // Browser versions or window states that prevent opening can use the badge.
  }
}

async function startHost(detail, format, override) {
  const query = new URLSearchParams({ detail });
  if (format) query.set("format", format);
  if (override) query.set("override", "true");
  await api(`/start?${query}`, "POST");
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

async function startCapture(tabId, streamIdProvider, captureSource = "tab", override = false, confirmInPopup = false) {
  if (startingShare) throw new Error("A Chrome share is already starting.");
  startingShare = true;
  let hostStarted = false;
  let preserveExisting = false;
  try {
    if (await restoreActiveShare()) {
      if (!override) {
        preserveExisting = true;
        if (confirmInPopup) return { confirmation: true };
        await openOverridePrompt({ mode: captureSource, tabId });
        return;
      }
      await stopShare();
    }
    if (!override && await sharePreflight()) {
      if (confirmInPopup) return { confirmation: true };
      await openOverridePrompt({ mode: captureSource, tabId });
      return;
    }
    const streamId = await (typeof streamIdProvider === "function" ? streamIdProvider() : streamIdProvider);
    beginToolbarLoading();
    const settings = await extensionSettings();
    const captureId = crypto.randomUUID();
    await ensureOffscreen();
    const prepared = await sendOffscreen({
      type: "PREPARE_CAPTURE",
      streamId,
      tabId,
      captureSource,
      captureId,
      endpoint: HOST,
      sessionToken: settings.sessionToken,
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
    await startHost(settings.detail, "", override);
    hostStarted = true;
    await setActiveShare({ mode: captureSource, tabId, captureId });
    await chrome.storage.session.remove("shareError");
    const sourceName = captureSource === "desktop" ? "screen or window" : "Chrome tab";
    setBadge("ON", `Forwarding a ${sourceName} to the TomTom`);
    const started = await sendOffscreen({ type: "BEGIN_CAPTURE" });
    if (!started?.ok) throw new Error(started?.error || "Could not start sending capture frames.");
  } catch (error) {
    if (!preserveExisting) {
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
      }
    }
    await setShareError(error);
    throw error;
  } finally {
    startingShare = false;
  }
}

function startDesktopCapture(tabId, override = false) {
  const streamIdProvider = () => new Promise((resolve) => {
    // The stream is consumed by the extension's offscreen page, not a tab-origin frame.
    chrome.desktopCapture.chooseDesktopMedia(["screen", "window"], resolve);
  }).then((streamId) => {
    if (!streamId) throw new Error("Screen or window selection was cancelled.");
    return streamId;
  });
  return startCapture(tabId, streamIdProvider, "desktop", override);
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

async function startVideo(tabId, frameId, srcUrl, override = false) {
  if (startingShare) throw new Error("A Chrome share is already starting.");
  startingShare = true;
  let hostStarted = false;
  let preserveExisting = false;
  try {
    if (await restoreActiveShare()) {
      if (!override) {
        preserveExisting = true;
        await openOverridePrompt({ mode: "video", tabId, frameId, srcUrl });
        return;
      }
      await stopShare();
    }
    if (!override && await sharePreflight()) {
      await openOverridePrompt({ mode: "video", tabId, frameId, srcUrl });
      return;
    }
    beginToolbarLoading();
    await installVideoCapture();
    await chrome.scripting.executeScript({
      target: { tabId, frameIds: [frameId] },
      files: ["capture-core.js", "video-content.js"]
    });
    const settings = await extensionSettings();
    const prepared = await chrome.tabs.sendMessage(tabId, { type: "PREPARE_VIDEO", srcUrl }, { frameId });
    if (!prepared?.ok) throw new Error(prepared?.error || "Right-click a video element to send it.");
    const captureId = crypto.randomUUID();
    await startHost(settings.detail, settings.detail === "exact" ? "rgb565" : "rgb332", override);
    hostStarted = true;
    await setActiveShare({ mode: "video", tabId, frameId, captureId });
    await chrome.storage.session.remove("shareError");
    setBadge("ON", "Forwarding a Chrome video to the TomTom");
    const started = await chrome.tabs.sendMessage(tabId, {
      type: "BEGIN_VIDEO",
      captureId,
      fps: Math.min(15, Math.max(5, Number(settings.fps) || 15)),
      fit: settings.fit
    }, { frameId });
    if (!started?.ok) throw new Error(started?.error || "Could not start capturing the video.");
  } catch (error) {
    if (!preserveExisting) {
      await chrome.tabs.sendMessage(tabId, { type: "STOP_VIDEO" }, { frameId }).catch(() => {});
      if (hostStarted) {
        await api("/stop", "POST").catch(() => {});
        await setActiveShare(null);
      }
    }
    await setShareError(error);
    throw error;
  } finally {
    startingShare = false;
  }
}

function getTabCaptureStreamId(tabId) {
  try {
    return Promise.resolve(chrome.tabCapture.getMediaStreamId({ targetTabId: tabId })).then(
      (streamId) => ({ streamId }),
      (error) => ({ error })
    );
  } catch (error) {
    return Promise.resolve({ error });
  }
}

async function startVideoFromMenu(tabId, frameId, srcUrl, override = false) {
  const streamIdResult = getTabCaptureStreamId(tabId);
  const settings = await extensionSettings();
  if (settings.includeCaptions !== true) {
    return override ? startVideo(tabId, frameId, srcUrl, true) : startVideo(tabId, frameId, srcUrl);
  }

  const result = await streamIdResult;
  if (result.error) {
    throw new Error(`Could not prepare whole-tab capture for subtitles: ${extensionError(result.error)}`);
  }
  if (typeof result.streamId !== "string" || !result.streamId) {
    throw new Error("Chrome did not provide a tab capture ID. Check tab-capture permissions and retry.");
  }
  return startCapture(tabId, Promise.resolve(result.streamId), "tab", override);
}

async function stopShare() {
  stopToolbarLoading();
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
  let stopError = null;
  try {
    await api("/stop", "POST");
  } catch (error) {
    stopError = error;
  }
  if (stopError) {
    const message = `Local capture stopped, but FractureOS could not confirm the host stopped forwarding: ${extensionError(stopError)}`;
    await setShareError(message);
    return { ok: false, error: message };
  }
  await chrome.storage.session.remove("shareError");
  setBadge("", "Send to TomTom");
  return { ok: true };
}

async function status() {
  try {
    const settings = await extensionSettings();
    if (!settings.sessionToken) {
      const health = await api("/health");
      if (!health?.ready) throw new Error("The FractureOS extension host is not ready yet. Try again in a moment.");
      setBadge("PAIR", "Pair the extension with FractureOS");
      return {
        ok: false,
        state: "unpaired",
        error: "FractureOS is running. Open Pairing and settings, then enter a code from FractureOS > Forwarding > Chrome extension pairing."
      };
    }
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
      if (!busy) {
        const saved = await chrome.storage.session.get("shareError");
        if (saved.shareError) {
          setBadge("!", saved.shareError);
          return { ...result, ok: true, state: "error", message: saved.shareError, busy: false };
        }
      }
      setBadge(busy ? "BUSY" : "", busy ? "Another screen share is active" : "Send to TomTom");
    }
    return { ok: true, state: result.running ? "sharing" : busy ? "busy" : "ready", ...result, busy };
  } catch (error) {
    setBadge("!", "FractureOS connection needs attention");
    const state = error.status === 401 ? "unpaired" : error.status === 409 ? "busy" : "offline";
    return { ok: false, state, error: extensionError(error, error.status) };
  }
}

async function disconnectExtension(confirmed) {
  const settings = await extensionSettings();
  if (!confirmed) {
    const share = await restoreActiveShare();
    const running = !share && settings.sessionToken
      ? (await api("/stats").catch(() => null))?.running === true
      : false;
    if (share || running || startingShare) return { ok: true, confirmation: true };
  }
  if (startingShare) throw new Error("Wait for the current share to finish starting, then disconnect.");
  await stopShare().catch(() => {});
  let hostRevoked = false;
  let revokeError = null;
  if (settings.sessionToken) {
    try {
      await api("/unpair", "POST");
      hostRevoked = true;
    } catch (error) {
      revokeError = error;
    } finally {
      await chrome.storage.local.remove(["sessionToken", "pairingCode"]);
    }
  }
  await chrome.storage.session.remove("shareError");
  return {
    ok: true,
    hostRevoked,
    message: hostRevoked
      ? "Extension disconnected and access revoked in FractureOS."
      : revokeError
        ? `Extension disconnected on this browser, but the Windows app could not be reached to revoke its saved pairing. Revoke it from FractureOS > Forwarding > Chrome extension pairing when the app is available. ${extensionError(revokeError)}`
        : "Extension disconnected. If the Windows app is unavailable, revoke its pairing from FractureOS > Forwarding > Chrome extension pairing."
  };
}

function isToolbarPopup(sender) {
  return sender.id === chrome.runtime.id &&
    sender.url === chrome.runtime.getURL("popup.html");
}

async function handleOverridePrompt(message) {
  const saved = await chrome.storage.session.get(MENU_REPLACEMENT_KEY);
  const share = saved[MENU_REPLACEMENT_KEY];
  if (share && share.expires <= Date.now()) {
    await chrome.storage.session.remove(MENU_REPLACEMENT_KEY);
  }
  const pending = share && share.expires > Date.now() ? share : null;
  if (message.type === "GET_OVERRIDE_PROMPT") {
    return { ok: true, prompt: pending && { id: pending.id, mode: pending.mode } };
  }
  if (!pending || pending.id !== message.id) {
    throw new Error("This stream-switch request has expired. Start sharing again.");
  }
  await chrome.storage.session.remove(MENU_REPLACEMENT_KEY);
  if (message.type === "CANCEL_OVERRIDE") return { ok: true };
  if (pending.mode === "desktop") {
    await startDesktopCapture(pending.tabId, true);
  } else if (pending.mode === "video") {
    await startVideoFromMenu(pending.tabId, pending.frameId, pending.srcUrl, true);
  } else {
    await startCapture(
      pending.tabId,
      () => chrome.tabCapture.getMediaStreamId({ targetTabId: pending.tabId }),
      "tab",
      true
    );
  }
  return { ok: true };
}

chrome.contextMenus.onClicked.addListener((info, tab) => {
  if (!tab?.id) return;
  let start;
  try {
    switch (info.menuItemId) {
      case TAB_MENU:
        start = startCapture(tab.id, () => chrome.tabCapture.getMediaStreamId({ targetTabId: tab.id }));
        break;
      case VIDEO_MENU:
        start = startVideoFromMenu(tab.id, info.frameId || 0, info.srcUrl);
        break;
      case DESKTOP_MENU:
        start = startDesktopCapture(tab.id);
        break;
      default:
        return;
    }
  } catch (error) {
    setShareError(error);
    return;
  }
  start.catch((error) => {
    setShareError(error);
  });
});

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (message?.target === "offscreen") return false;
  if (message?.type === "GET_STATUS") {
    status().then(sendResponse);
    return true;
  }
  if (message?.type === "TEST_CONNECTION" && sender.id === chrome.runtime.id) {
    status().then((result) => {
      if (!result.ok) return sendResponse(result);
      return sharePreflight().then(
        async () => {
          await chrome.storage.session.remove("shareError");
          sendResponse({ ok: true, state: result.state });
        },
        (error) => {
          const message = extensionError(error);
          const state = /already active|already running|busy/i.test(message) ? "busy" : "offline";
          sendResponse({ ok: false, state, error: message });
        }
      );
    });
    return true;
  }
  if (message?.type === "START_TAB" && isToolbarPopup(sender)) {
    if (!Number.isInteger(message.tabId)) {
      sendResponse({ ok: false, error: "Could not find the active tab." });
      return false;
    }
    startCapture(
      message.tabId,
      () => chrome.tabCapture.getMediaStreamId({ targetTabId: message.tabId }),
      "tab",
      message.confirmed === true,
      true
    ).then((result) => sendResponse({ ok: true, ...result }),
      (error) => sendResponse({ ok: false, error: extensionError(error) }));
    return true;
  }
  if (message?.type === "STOP" && sender.id === chrome.runtime.id) {
    stopShare().then(sendResponse);
    return true;
  }
  if (message?.type === "DISCONNECT" && sender.id === chrome.runtime.id) {
    disconnectExtension(message.confirmed === true).then(sendResponse, (error) => sendResponse({ ok: false, error: extensionError(error) }));
    return true;
  }
  if (["GET_OVERRIDE_PROMPT", "CONFIRM_OVERRIDE", "CANCEL_OVERRIDE"].includes(message?.type) && isToolbarPopup(sender)) {
    handleOverridePrompt(message).then(sendResponse, (error) => sendResponse({ ok: false, error: extensionError(error) }));
    return true;
  }
  if (message?.type === "STOP_VIDEO" && sender.id === chrome.runtime.id && activeShare?.mode === "video") {
    stopShare().then(sendResponse);
    return true;
  }
  if (["VIDEO_ENDED", "TAB_ENDED", "TAB_ERROR"].includes(message?.type) &&
      sender.id === chrome.runtime.id && message.captureId) {
    (async () => {
      const share = await restoreActiveShare();
      if (!share || share.captureId !== message.captureId) return;
      if (message.type === "VIDEO_ENDED") {
        if (share.mode !== "video" || sender.tab?.id !== share.tabId || (sender.frameId || 0) !== share.frameId) return;
      } else if (!["tab", "desktop"].includes(share.mode)) return;
      await stopShare();
      if (message.type === "TAB_ERROR") await setShareError(message.error || "Tab capture failed.");
    })();
    return false;
  }
  return false;
});

chrome.runtime.onConnect.addListener((port) => {
  if (!port.name.startsWith("video-capture:") || port.sender?.id !== chrome.runtime.id) return;
  const captureId = port.name.slice("video-capture:".length);
  const isCurrent = () => Boolean(captureId) && activeShare?.mode === "video" &&
    activeShare.captureId === captureId && port.sender?.tab?.id === activeShare.tabId &&
    (port.sender.frameId || 0) === activeShare.frameId;
  port.onMessage.addListener(async (message) => {
    await restoreActiveShare();
    if (!isCurrent()) return;
    if (message?.type === "VIDEO_ERROR" && activeShare?.mode === "video") {
      stopShare().then(() => setShareError(message.error || "Video capture failed."));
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
      if (isCurrent()) stopShare().then(() => setShareError(error));
    } finally {
      framePending = false;
    }
  });
  port.onDisconnect.addListener(async () => {
    await restoreActiveShare();
    if (isCurrent()) stopShare();
  });
});
