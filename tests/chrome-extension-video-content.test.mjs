import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("../chrome-extension/video-content.js", import.meta.url), "utf8");

function createVideoContent() {
  const context = vm.createContext({
    chrome: { runtime: { onMessage: { addListener() {} } } },
    document: { addEventListener() {} },
    fractureBytesToBase64: () => "Zg==",
    setTimeout,
    clearTimeout
  });
  vm.runInContext(
    `${source}\nglobalThis.testHooks = { fractureSendVideoFrame, fractureFindEpisodeVideo };`,
    context
  );
  return context.testHooks;
}

function createEvent() {
  const listeners = new Set();
  return {
    addListener(listener) { listeners.add(listener); },
    removeListener(listener) { listeners.delete(listener); },
    dispatch(value) {
      for (const listener of [...listeners]) listener(value);
    },
    get size() { return listeners.size; }
  };
}

function createPort(postMessage = () => {}) {
  return {
    onMessage: createEvent(),
    onDisconnect: createEvent(),
    postMessage
  };
}

test("video frame resolves after a host acknowledgement and removes listeners", async () => {
  const port = createPort(() => port.onMessage.dispatch({ type: "FRAME_RESULT", ok: true }));

  await createVideoContent().fractureSendVideoFrame(port, new Uint8Array([1]));

  assert.equal(port.onMessage.size, 0);
  assert.equal(port.onDisconnect.size, 0);
});

test("video frame rejects promptly when its port disconnects", async () => {
  const port = createPort();
  const pending = createVideoContent().fractureSendVideoFrame(port, new Uint8Array([1]));
  port.onDisconnect.dispatch();

  await assert.rejects(pending, /video capture connection closed/i);
  assert.equal(port.onMessage.size, 0);
  assert.equal(port.onDisconnect.size, 0);
});

test("video frame converts a synchronous disconnected-port exception into a rejection", async () => {
  const port = createPort(() => {
    throw new Error("Attempting to use a disconnected port object");
  });

  await assert.rejects(
    createVideoContent().fractureSendVideoFrame(port, new Uint8Array([1])),
    /disconnected port object/
  );
  assert.equal(port.onMessage.size, 0);
  assert.equal(port.onDisconnect.size, 0);
});

test("video capture follows an unambiguous episode replacement without ending the share", async () => {
  let listener, pumpCalls = 0, ended = 0;
  const oldTrack = { readyState: "live", stop() { this.readyState = "ended"; } };
  const newTrack = { readyState: "live", stop() { this.readyState = "ended"; } };
  const video = (track) => ({ isConnected: true, ended: false, readyState: 4,
    getBoundingClientRect: () => ({ width: 320, height: 240 }),
    captureStream: () => ({ getVideoTracks: () => [track], getTracks: () => [track] }) });
  const oldVideo = video(oldTrack), nextVideo = video(newTrack);
  let currentVideo = oldVideo;
  const port = { onDisconnect: { addListener() {} }, disconnect() {}, postMessage() {} };
  const context = vm.createContext({
    chrome: { runtime: { onMessage: { addListener(fn) { listener = fn; } },
      connect: () => port, sendMessage: async () => { ended++; } } },
    document: { addEventListener() {}, querySelectorAll: () => [currentVideo] },
    fracturePump: async () => { pumpCalls++; if (pumpCalls === 1) { oldVideo.isConnected = false; currentVideo = nextVideo; return; } await new Promise(() => {}); },
    setTimeout: (fn) => { queueMicrotask(fn); return 1; }, clearTimeout() {},
    setInterval: () => 1, clearInterval() {}, Date, queueMicrotask
  });
  vm.runInContext(source, context);
  const send = (message) => new Promise((resolve) => listener(message, {}, resolve));
  assert.equal((await send({ type: "PREPARE_VIDEO" })).ok, true);
  assert.equal((await send({ type: "BEGIN_VIDEO", captureId: "test", fps: 15, fit: "fit" })).ok, true);
  for (let i = 0; i < 10 && pumpCalls < 2; i++) await new Promise((resolve) => setImmediate(resolve));
  assert.equal(pumpCalls, 2);
  assert.equal(ended, 0);
  await send({ type: "STOP_VIDEO" });
  assert.equal(newTrack.readyState, "ended");
});


test("episode recovery refuses an ambiguous replacement", () => {
  const { fractureFindEpisodeVideo } = createVideoContent();
  const video = () => ({ isConnected: true, ended: false, readyState: 4, captureStream() {}, getBoundingClientRect: () => ({ width: 320, height: 240 }) });
  assert.equal(fractureFindEpisodeVideo(null, { querySelectorAll: () => [video(), video()] }), null);
});
