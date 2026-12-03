import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("../chrome-extension/background.js", import.meta.url), "utf8");

function createBackground(
  includeCaptions,
  getStreamId = () => Promise.resolve("tab-stream-id"),
  chooseDesktopMedia = (_sources, callback) => callback("desktop-stream-id"),
  options = {}
) {
  const streamRequests = [];
  const desktopRequests = [];
  const fetchRequests = [];
  const tabsCreated = [];
  const popupRequests = [];
  const sessionValues = {};
  const cleanup = { runtimeMessages: [], tabMessages: [], closeDocumentCalls: 0 };
  let runtimeMessageListener;
  let runtimeConnectListener;
  const context = vm.createContext({
    URLSearchParams,
    crypto: { randomUUID: () => "test-capture-id" },
    fetch: async (url, init) => {
      fetchRequests.push({ url: String(url), init });
      return options.fetch ? options.fetch(String(url), init) : {
        ok: false,
        status: 503,
        async text() { return "No fake API response configured."; },
        async json() { return {}; }
      };
    },
    chrome: {
      runtime: {
        id: "test-extension",
        getURL(path) { return `chrome-extension://test-extension/${path}`; },
        onInstalled: { addListener() {} },
        onMessage: { addListener(listener) { runtimeMessageListener = listener; } },
        onConnect: { addListener(listener) { runtimeConnectListener = listener; } },
        async sendMessage(message) {
          cleanup.runtimeMessages.push(message);
          return { ok: true };
        }
      },
      contextMenus: {
        onClicked: { addListener() {} }
      },
      action: {
        async openPopup() {
          popupRequests.push(true);
          await options.openPopup?.();
        },
        setBadgeText() {},
        setTitle() {},
        setBadgeBackgroundColor() {}
      },
      offscreen: {
        async hasDocument() { return true; },
        async closeDocument() { cleanup.closeDocumentCalls++; }
      },
      tabs: {
        async create(options) { tabsCreated.push(options); return { id: tabsCreated.length }; },
        async sendMessage(tabId, message, options) {
          cleanup.tabMessages.push({ tabId, message, options });
          return { ok: true };
        }
      },
      storage: {
        local: {
          async get(defaults) { return { ...defaults, includeCaptions, sessionToken: options.sessionToken || "" }; },
          async set() {},
          async remove() {}
        },
        session: {
          async get(key) {
            if (typeof key === "string") return { [key]: sessionValues[key] };
            return { ...sessionValues };
          },
          async set(values) { Object.assign(sessionValues, values); },
          async remove(key) {
            for (const item of Array.isArray(key) ? key : [key]) delete sessionValues[item];
          }
        }
      },
      scripting: { async executeScript() {} },
      tabCapture: {
        getMediaStreamId(options) {
          streamRequests.push(options);
          return getStreamId(options);
        }
      },
      desktopCapture: {
        chooseDesktopMedia(sources, callback) {
          desktopRequests.push({
            sources: JSON.parse(JSON.stringify(sources)),
            argumentCount: arguments.length,
            callbackType: typeof callback
          });
          return chooseDesktopMedia(sources, callback);
        }
      }
    }
  });
  vm.runInContext(
    `${source}\nglobalThis.testHooks = {
      startVideoFromMenu,
      startDesktopCapture,
      startCapture,
      startVideo,
      runStartCapture: startCapture,
      setActiveShare(share) { activeShare = share; },
      getActiveShare() { return activeShare; },
      isStartingShare() { return startingShare; },
      setStartVideo(fn) { startVideo = fn; },
      setStartCapture(fn) { startCapture = fn; }
    };`,
    context
  );
  return { hooks: context.testHooks, streamRequests, desktopRequests, fetchRequests, tabsCreated, popupRequests, cleanup, sessionValues,
    connect(port) { runtimeConnectListener(port); },
    dispatchMessage(message, sender) {
      return new Promise((resolve) => {
        const keepOpen = runtimeMessageListener(message, sender, resolve);
        if (!keepOpen) resolve(undefined);
      });
    }
  };
}

test("video menu keeps video-only capture as the default", async () => {
  const { hooks, streamRequests } = createBackground(false);
  const starts = [];
  hooks.setStartVideo(async (...args) => starts.push(["video", ...args]));
  hooks.setStartCapture(async (...args) => starts.push(["tab", ...args]));

  const start = hooks.startVideoFromMenu(42, 3, "https://example.test/video.mp4");
  assert.deepEqual(JSON.parse(JSON.stringify(streamRequests)), [{ targetTabId: 42 }]);
  await start;

  assert.deepEqual(starts, [["video", 42, 3, "https://example.test/video.mp4"]]);
  assert.deepEqual(JSON.parse(JSON.stringify(streamRequests)), [{ targetTabId: 42 }]);
});

test("caption-enabled video menu starts whole-tab capture synchronously prepared from the user action", async () => {
  const { hooks, streamRequests } = createBackground(true);
  const starts = [];
  hooks.setStartVideo(async (...args) => starts.push(["video", ...args]));
  hooks.setStartCapture(async (...args) => {
    starts.push(["tab", args[0], await args[1], args[2]]);
  });

  const start = hooks.startVideoFromMenu(42, 3, "https://example.test/video.mp4");
  assert.deepEqual(JSON.parse(JSON.stringify(streamRequests)), [{ targetTabId: 42 }]);
  await start;

  assert.deepEqual(starts, [["tab", 42, "tab-stream-id", "tab"]]);
  assert.deepEqual(JSON.parse(JSON.stringify(streamRequests)), [{ targetTabId: 42 }]);
});

test("caption-enabled video menu reports whole-tab permission errors", async () => {
  const { hooks } = createBackground(true, () => Promise.reject(new Error("tabCapture permission denied")));
  hooks.setStartVideo(async () => assert.fail("must not fall back to video-only capture"));
  hooks.setStartCapture(async () => assert.fail("capture must not start without a stream id"));
  await assert.rejects(
    hooks.startVideoFromMenu(42, 3, "https://example.test/video.mp4"),
    /Could not prepare whole-tab capture for subtitles/
  );
});

test("caption-enabled video menu rejects an empty tab capture ID", async () => {
  const { hooks } = createBackground(true, () => Promise.resolve(""));
  hooks.setStartVideo(async () => assert.fail("must not fall back to video-only capture"));
  hooks.setStartCapture(async () => assert.fail("capture must not start without a stream id"));
  await assert.rejects(
    hooks.startVideoFromMenu(42, 3, "https://example.test/video.mp4"),
    /Chrome did not provide a tab capture ID/
  );
});

test("screen and window picker uses the callback overload without a target tab", async () => {
  const { hooks, desktopRequests } = createBackground(false);
  const starts = [];
  hooks.setStartCapture(async (tabId, streamIdProvider, source) => {
    starts.push([tabId, await (typeof streamIdProvider === "function" ? streamIdProvider() : streamIdProvider), source]);
  });

  await hooks.startDesktopCapture(42);

  assert.deepEqual(desktopRequests, [{
    sources: ["screen", "window"],
    argumentCount: 2,
    callbackType: "function"
  }]);
  assert.deepEqual(starts, [[42, "desktop-stream-id", "desktop"]]);
});

test("cancelling the screen and window picker returns an actionable error", async () => {
  const { hooks } = createBackground(false, undefined, (_sources, callback) => callback(""));
  hooks.setStartCapture(async (_tabId, streamIdProvider) =>
    typeof streamIdProvider === "function" ? streamIdProvider() : streamIdProvider
  );

  await assert.rejects(hooks.startDesktopCapture(42), /Screen or window selection was cancelled/);
});

test("a new tab request warns without stopping an existing desktop share", async () => {
  const { hooks, cleanup, tabsCreated, popupRequests } = createBackground(false);
  const activeShare = { mode: "desktop", tabId: 7 };
  hooks.setActiveShare(activeShare);

  await hooks.startCapture(42, Promise.resolve("new-tab-stream"), "tab");

  assert.deepEqual(JSON.parse(JSON.stringify(hooks.getActiveShare())), activeShare);
  assert.equal(hooks.isStartingShare(), false);
  assert.equal(tabsCreated.length, 0);
  assert.equal(popupRequests.length, 1);
  assert.deepEqual(cleanup.runtimeMessages, []);
  assert.deepEqual(cleanup.tabMessages, []);
  assert.equal(cleanup.closeDocumentCalls, 0);
});

test("a new video request warns without stopping an existing video share", async () => {
  const { hooks, cleanup, tabsCreated, popupRequests } = createBackground(false);
  const activeShare = { mode: "video", tabId: 42, frameId: 3 };
  hooks.setActiveShare(activeShare);

  await hooks.startVideo(42, 3, "https://example.test/video.mp4");

  assert.deepEqual(JSON.parse(JSON.stringify(hooks.getActiveShare())), activeShare);
  assert.equal(hooks.isStartingShare(), false);
  assert.equal(tabsCreated.length, 0);
  assert.equal(popupRequests.length, 1);
  assert.deepEqual(cleanup.tabMessages, []);
  assert.equal(cleanup.closeDocumentCalls, 0);
});

test("busy TomTom opens a warning before capture and only starts after confirmation", async () => {
  const { hooks, fetchRequests, tabsCreated, popupRequests, sessionValues, dispatchMessage } = createBackground(
    false,
    undefined,
    undefined,
    {
      sessionToken: "paired-token",
      async fetch(url) {
        if (url.includes("/preflight")) {
          return { ok: true, status: 200, async json() { return { busy: true }; } };
        }
        return { ok: true, status: 204, async json() { return null; } };
      }
    }
  );
  await hooks.runStartCapture(42, () => Promise.resolve("stream-id"), "tab");

  assert.equal(tabsCreated.length, 0);
  assert.equal(popupRequests.length, 1);
  assert.equal(fetchRequests.some(({ url }) => url.includes("/start")), false);
  const { id } = sessionValues.menuReplacement;
  const sender = { id: "test-extension", url: "chrome-extension://test-extension/popup.html" };
  const prompt = await dispatchMessage({ type: "GET_OVERRIDE_PROMPT" }, sender);
  assert.deepEqual(JSON.parse(JSON.stringify(prompt)), { ok: true, prompt: { id, mode: "tab" } });

  const confirmed = await dispatchMessage({ type: "CONFIRM_OVERRIDE", id }, sender);
  assert.deepEqual(JSON.parse(JSON.stringify(confirmed)), { ok: true });
  assert.equal(fetchRequests.some(({ url }) => /\/start\?.*override=true/.test(url)), true);
  assert.equal(sessionValues.menuReplacement, undefined);
  assert.deepEqual(JSON.parse(JSON.stringify(hooks.getActiveShare())), { mode: "tab", tabId: 42, captureId: "test-capture-id" });
});

test("screen/window selection waits until after the occupied-stream warning", async () => {
  const { hooks, desktopRequests, tabsCreated, popupRequests, fetchRequests, dispatchMessage, sessionValues } = createBackground(
    false,
    undefined,
    undefined,
    {
      sessionToken: "paired-token",
      async fetch() {
        return { ok: true, status: 200, async json() { return { busy: true }; } };
      }
    }
  );
  await hooks.startDesktopCapture(42);

  assert.equal(desktopRequests.length, 0, "the native source picker must wait for the user's confirmation");
  assert.equal(tabsCreated.length, 0);
  assert.equal(popupRequests.length, 1);
  const { id } = sessionValues.menuReplacement;
  const sender = { id: "test-extension", url: "chrome-extension://test-extension/popup.html" };
  const cancelled = await dispatchMessage({ type: "CANCEL_OVERRIDE", id }, sender);
  assert.deepEqual(JSON.parse(JSON.stringify(cancelled)), { ok: true });
  assert.equal(sessionValues.menuReplacement, undefined);
  assert.equal(fetchRequests.some(({ url }) => url.includes("/start") || url.includes("/stop")), false);
  assert.equal(desktopRequests.length, 0);
});

test("a rejected toolbar popup leaves a video replacement queued without opening a tab", async () => {
  const { hooks, popupRequests, tabsCreated, dispatchMessage, fetchRequests } = createBackground(false, undefined, undefined, {
    openPopup: async () => { throw new Error("Popup opening is unavailable"); }
  });
  hooks.setActiveShare({ mode: "video", tabId: 7, captureId: "current" });

  await hooks.startVideo(42, 3, "https://example.test/video.mp4");

  assert.equal(popupRequests.length, 1);
  assert.equal(tabsCreated.length, 0);
  const sender = { id: "test-extension", url: "chrome-extension://test-extension/popup.html" };
  const pending = await dispatchMessage({ type: "GET_OVERRIDE_PROMPT" }, sender);
  assert.equal(pending.prompt.mode, "video");
  await dispatchMessage({ type: "CANCEL_OVERRIDE", id: pending.prompt.id }, sender);
  assert.equal(hooks.getActiveShare().captureId, "current");
  assert.equal(fetchRequests.length, 0);
});

test("confirming a local-share replacement stops it before starting the new source", async () => {
  const { hooks, fetchRequests, tabsCreated, popupRequests, sessionValues, dispatchMessage } = createBackground(
    false,
    undefined,
    undefined,
    {
      sessionToken: "paired-token",
      async fetch() { return { ok: true, status: 204, async json() { return null; } }; }
    }
  );
  hooks.setActiveShare({ mode: "desktop", tabId: 7 });
  await hooks.startCapture(42, () => Promise.resolve("new-stream"), "tab");
  const { id } = sessionValues.menuReplacement;
  const sender = { id: "test-extension", url: "chrome-extension://test-extension/popup.html" };

  const result = await dispatchMessage({ type: "CONFIRM_OVERRIDE", id }, sender);
  assert.deepEqual(JSON.parse(JSON.stringify(result)), { ok: true });
  assert.equal(fetchRequests.some(({ url }) => url.endsWith("/stop")), true);
  assert.equal(fetchRequests.some(({ url }) => /\/start\?.*override=true/.test(url)), true);
  assert.deepEqual(JSON.parse(JSON.stringify(hooks.getActiveShare())), { mode: "tab", tabId: 42, captureId: "test-capture-id" });
});


test("stale capture events cannot stop a replacement share", async () => {
  const { hooks, dispatchMessage, fetchRequests } = createBackground(false, undefined, undefined, { sessionToken: "a".repeat(64) });
  hooks.setActiveShare({ mode: "tab", tabId: 42, captureId: "new" });
  const sender = { id: "test-extension" };
  await dispatchMessage({ type: "TAB_ENDED", captureId: "old" }, sender);
  await dispatchMessage({ type: "TAB_ERROR", captureId: "old", error: "old failure" }, sender);
  assert.equal(hooks.getActiveShare().captureId, "new");
  assert.equal(fetchRequests.length, 0);
});


test("toolbar replacement waits for confirmation in the popup", async () => {
  const { hooks, dispatchMessage, tabsCreated, streamRequests, fetchRequests } = createBackground(false, undefined, undefined, {
    sessionToken: "a".repeat(64),
    fetch: async () => ({ ok: true, status: 204 })
  });
  const sender = { id: "test-extension", url: "chrome-extension://test-extension/popup.html" };
  const request = { type: "START_TAB", tabId: 7 };
  hooks.setActiveShare({ mode: "tab", tabId: 7, captureId: "old" });

  const pending = await dispatchMessage(request, sender);
  assert.equal(pending.ok, true);
  assert.equal(pending.confirmation, true);
  assert.equal(tabsCreated.length, 0);
  assert.equal(streamRequests.length, 0);
  assert.equal(fetchRequests.length, 0);
  assert.equal(hooks.getActiveShare().captureId, "old");

  const confirmed = await dispatchMessage({ ...request, confirmed: true }, sender);
  assert.equal(confirmed.ok, true);
  assert.equal(tabsCreated.length, 0);
  assert.equal(streamRequests.length, 1);
  assert.equal(streamRequests[0].targetTabId, 7);
  assert.deepEqual(fetchRequests.map(({ url }) => new URL(url).pathname), ["/stop", "/start"]);
  assert.equal(new URL(fetchRequests[1].url).searchParams.get("override"), "true");
  assert.equal(hooks.getActiveShare().captureId, "test-capture-id");
});

test("current capture ending still stops its share", async () => {
  const { hooks, dispatchMessage } = createBackground(false, undefined, undefined, {
    sessionToken: "a".repeat(64),
    fetch: async () => ({ ok: true, status: 204 })
  });
  hooks.setActiveShare({ mode: "tab", tabId: 42, captureId: "current" });
  await dispatchMessage({ type: "TAB_ENDED", captureId: "current" }, { id: "test-extension" });
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(hooks.getActiveShare(), null);
});


test("an old video port disconnect cannot stop the new video", async () => {
  const { hooks, connect, dispatchMessage } = createBackground(false);
  hooks.setActiveShare({ mode: "video", tabId: 42, frameId: 0, captureId: "new" });
  let disconnected;
  connect({ name: "video-capture:old", sender: { id: "test-extension", tab: { id: 42 }, frameId: 0 },
    onMessage: { addListener() {} }, onDisconnect: { addListener(fn) { disconnected = fn; } } });
  disconnected();
  await dispatchMessage({ type: "VIDEO_ENDED", captureId: "old" }, { id: "test-extension", tab: { id: 42 } });
  assert.equal(hooks.getActiveShare().captureId, "new");
});

test("capture end after worker restart restores the saved share", async () => {
  const { hooks, dispatchMessage, sessionValues } = createBackground(false, undefined, undefined, {
    sessionToken: "a".repeat(64), fetch: async () => ({ ok: true, status: 204 })
  });
  sessionValues.activeShare = { mode: "tab", tabId: 42, captureId: "saved" };
  hooks.setActiveShare(null);
  await dispatchMessage({ type: "TAB_ENDED", captureId: "saved" }, { id: "test-extension" });
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(hooks.getActiveShare(), null);
  assert.equal(sessionValues.activeShare, undefined);
});

test("disconnect checks for an active share before stopping or revoking", async () => {
  const { hooks, dispatchMessage, fetchRequests } = createBackground(false, undefined, undefined, {
    sessionToken: "a".repeat(64),
    fetch: async () => ({ ok: true, status: 204 })
  });
  const sender = { id: "test-extension" };
  hooks.setActiveShare({ mode: "tab", tabId: 42, captureId: "active" });
  const pending = await dispatchMessage({ type: "DISCONNECT" }, sender);
  assert.equal(pending.confirmation, true);
  assert.equal(hooks.getActiveShare().captureId, "active");
  assert.equal(fetchRequests.length, 0);

  const result = await dispatchMessage({ type: "DISCONNECT", confirmed: true }, sender);
  assert.equal(result.hostRevoked, true);
  assert.equal(hooks.getActiveShare(), null);
  assert.deepEqual(fetchRequests.map(({url, init}) => [new URL(url).pathname, init.method]),
    [["/stop", "POST"], ["/unpair", "POST"]]);
});
