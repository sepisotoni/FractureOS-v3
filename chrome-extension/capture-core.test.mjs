import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("./capture-core.js", import.meta.url), "utf8");
const context = vm.createContext({ btoa, performance, setTimeout });
vm.runInContext(
  `${source}\nglobalThis.testHooks = { fractureComputeRects, fractureBytesToBase64, fractureToRGB565, fractureDrawCursor, fracturePump };`,
  context
);
const { fractureComputeRects, fractureBytesToBase64, fractureToRGB565, fractureDrawCursor, fracturePump } = context.testHooks;

test("Fit preserves a 16:9 picture with centered letterboxing", () => {
  const rect = fractureComputeRects(1920, 1080, false);
  assert.deepEqual(JSON.parse(JSON.stringify(rect)), {
    sx: 0,
    sy: 0,
    cropWidth: 1920,
    cropHeight: 1080,
    dx: 0,
    dy: 30,
    drawWidth: 320,
    drawHeight: 180
  });
});

test("Fill crops a 16:9 picture symmetrically to 4:3", () => {
  const rect = fractureComputeRects(1920, 1080, true);
  assert.equal(rect.sx, 240);
  assert.equal(rect.sy, 0);
  assert.equal(rect.cropWidth, 1440);
  assert.equal(rect.cropHeight, 1080);
  assert.deepEqual([rect.dx, rect.dy, rect.drawWidth, rect.drawHeight], [0, 0, 320, 240]);
});

test("RGB565 conversion uses the little-endian wire format", () => {
  const pixels = fractureToRGB565(new Uint8ClampedArray([255, 0, 255, 255, 0, 255, 0, 255]));
  assert.deepEqual(Array.from(pixels), [0x1f, 0xf8, 0xe0, 0x07]);
});

test("RGB565 conversion reuses its output buffer", () => {
  const output = new Uint8Array(4);
  const result = fractureToRGB565(new Uint8ClampedArray([255, 0, 255, 255, 0, 255, 0, 255]), output);
  assert.equal(result, output);
  assert.deepEqual(Array.from(result), [0x1f, 0xf8, 0xe0, 0x07]);
});

test("tab cursor is overlaid at the scaled pointer location", () => {
  const calls = [];
  const canvas = {
    save: () => calls.push(["save"]),
    restore: () => calls.push(["restore"]),
    translate: (x, y) => calls.push(["translate", x, y]),
    beginPath: () => calls.push(["beginPath"]),
    moveTo: (...point) => calls.push(["moveTo", ...point]),
    lineTo: (...point) => calls.push(["lineTo", ...point]),
    closePath: () => calls.push(["closePath"]),
    fill: () => calls.push(["fill"]),
    stroke: () => calls.push(["stroke"])
  };
  const rect = fractureComputeRects(640, 360, false);
  assert.equal(fractureDrawCursor(canvas, {
    visible: true,
    x: 320,
    y: 180,
    viewportWidth: 640,
    viewportHeight: 360
  }, 640, 360, rect), true);
  assert.deepEqual(calls[1], ["translate", 160, 120]);
});

test("tab cursor is omitted when outside the selected Fill crop", () => {
  const canvas = { save() { assert.fail("out-of-crop cursor must not be drawn"); } };
  const rect = fractureComputeRects(640, 360, true);
  assert.equal(fractureDrawCursor(canvas, {
    visible: true,
    x: 0,
    y: 180,
    viewportWidth: 640,
    viewportHeight: 360
  }, 640, 360, rect), false);
});

test("tab cursor movement sends an updated frame when the captured tab is static", async () => {
  let resolvePendingFrame;
  let reads = 0;
  const translations = [];
  class TestCanvas {
    getContext() {
      return {
        fillRect() {},
        drawImage() {},
        getImageData() { return { data: new Uint8ClampedArray(320 * 240 * 4) }; },
        save() {},
        restore() {},
        translate(x, y) { translations.push([x, y]); },
        beginPath() {},
        moveTo() {},
        lineTo() {},
        closePath() {},
        fill() {},
        stroke() {}
      };
    }
  }
  class TestProcessor {
    constructor() {
      this.readable = {
        getReader: () => ({
          read() {
            reads++;
            if (reads === 1) {
              return Promise.resolve({
                value: { displayWidth: 640, displayHeight: 360, close() {} },
                done: false
              });
            }
            return new Promise((resolve) => { resolvePendingFrame = resolve; });
          },
          async cancel() {
            resolvePendingFrame?.({ done: true });
          }
        })
      };
    }
  }
  context.OffscreenCanvas = TestCanvas;
  context.MediaStreamTrackProcessor = TestProcessor;

  let cursor = null;
  let version = 0;
  let resolveCursorChange;
  const cursorProvider = {
    get current() { return cursor; },
    get version() { return version; },
    update(value) {
      cursor = value;
      version++;
      resolveCursorChange?.(version);
      resolveCursorChange = null;
    },
    waitForChange(afterVersion) {
      if (version !== afterVersion) return Promise.resolve(version);
      return new Promise((resolve) => { resolveCursorChange = resolve; });
    }
  };
  let sendCount = 0;
  let resolveFirstSend;
  let resolveSecondSend;
  const firstSend = new Promise((resolve) => { resolveFirstSend = resolve; });
  const secondSend = new Promise((resolve) => { resolveSecondSend = resolve; });
  const pump = fracturePump(
    {},
    { fps: 30, fit: "fit" },
    async () => {
      sendCount++;
      if (sendCount === 1) resolveFirstSend();
      if (sendCount === 2) resolveSecondSend();
    },
    () => {},
    () => {},
    cursorProvider
  );
  await firstSend;
  cursorProvider.update({
    visible: true,
    x: 320,
    y: 180,
    viewportWidth: 640,
    viewportHeight: 360
  });
  await secondSend;
  resolvePendingFrame({ done: true });
  await pump;
  assert.equal(sendCount, 2);
  assert.deepEqual(translations, [[160, 120]]);
});

test("base64 encoding handles payloads larger than the spread-call chunk", () => {
  const payload = Uint8Array.from({ length: 153600 }, (_, i) => i & 0xff);
  const encoded = fractureBytesToBase64(payload);
  assert.equal(encoded.length, 204800);
  assert.deepEqual(Array.from(Buffer.from(encoded, "base64")), Array.from(payload));
});
