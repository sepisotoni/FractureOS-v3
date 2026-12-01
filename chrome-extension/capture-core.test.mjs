import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = fs.readFileSync(new URL("./capture-core.js", import.meta.url), "utf8");
const context = vm.createContext({ btoa });
vm.runInContext(
  `${source}\nglobalThis.testHooks = { fractureComputeRects, fractureBytesToBase64, fractureToRGB565 };`,
  context
);
const { fractureComputeRects, fractureBytesToBase64, fractureToRGB565 } = context.testHooks;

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

test("base64 encoding handles payloads larger than the spread-call chunk", () => {
  const payload = Uint8Array.from({ length: 153600 }, (_, i) => i & 0xff);
  const encoded = fractureBytesToBase64(payload);
  assert.equal(encoded.length, 204800);
  assert.deepEqual(Array.from(Buffer.from(encoded, "base64")), Array.from(payload));
});
