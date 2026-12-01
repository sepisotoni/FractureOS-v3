import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("../chrome-extension/background.js", import.meta.url), "utf8");

function createBackground(
  includeCaptions,
  getStreamId = () => Promise.resolve("tab-stream-id"),
  chooseDesktopMedia = (_sources, callback) => callback("desktop-stream-id")
) {
  const streamRequests = [];
  const desktopRequests = [];
  const context = vm.createContext({
    chrome: {
      runtime: {
        id: "test-extension",
        onInstalled: { addListener() {} },
        onMessage: { addListener() {} },
        onConnect: { addListener() {} }
      },
      contextMenus: {
        onClicked: { addListener() {} }
      },
      storage: {
        local: {
          async get(defaults) { return { ...defaults, includeCaptions }; },
          async set() {},
          async remove() {}
        },
        session: {
          async get() { return {}; },
          async set() {},
          async remove() {}
        }
      },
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
      setStartVideo(fn) { startVideo = fn; },
      setStartCapture(fn) { startCapture = fn; }
    };`,
    context
  );
  return { hooks: context.testHooks, streamRequests, desktopRequests };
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
  hooks.setStartCapture(async (tabId, streamIdPromise, source) => {
    starts.push([tabId, await streamIdPromise, source]);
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
  hooks.setStartCapture(async (_tabId, streamIdPromise) => streamIdPromise);

  await assert.rejects(hooks.startDesktopCapture(42), /Screen or window selection was cancelled/);
});
