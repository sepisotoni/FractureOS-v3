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
    `${source}\nglobalThis.testHooks = { fractureSendVideoFrame };`,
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
