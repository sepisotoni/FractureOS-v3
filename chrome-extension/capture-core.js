function fractureComputeRects(sw, sh, fill) {
  const width = 320;
  const height = 240;
  let sx = 0;
  let sy = 0;
  let cropWidth = sw;
  let cropHeight = sh;
  let dx = 0;
  let dy = 0;
  let drawWidth = width;
  let drawHeight = height;
  if (fill) {
    const scale = Math.max(width / cropWidth, height / cropHeight);
    const visibleWidth = width / scale;
    const visibleHeight = height / scale;
    sx = (cropWidth - visibleWidth) / 2;
    sy = (cropHeight - visibleHeight) / 2;
    cropWidth = visibleWidth;
    cropHeight = visibleHeight;
  } else {
    const scale = Math.min(width / cropWidth, height / cropHeight);
    drawWidth = Math.max(1, Math.round(cropWidth * scale));
    drawHeight = Math.max(1, Math.round(cropHeight * scale));
    dx = (width - drawWidth) >> 1;
    dy = (height - drawHeight) >> 1;
  }
  return { sx, sy, cropWidth, cropHeight, dx, dy, drawWidth, drawHeight };
}

function fractureBytesToBase64(bytes) {
  let binary = "";
  const chunkSize = 0x8000;
  for (let offset = 0; offset < bytes.length; offset += chunkSize) {
    binary += String.fromCharCode(...bytes.subarray(offset, offset + chunkSize));
  }
  return btoa(binary);
}

function fractureToRGB565(rgba, pixels = new Uint8Array((rgba.length / 4) * 2)) {
  if (pixels.length !== (rgba.length / 4) * 2) {
    throw new RangeError("RGB565 output buffer has the wrong size.");
  }
  for (let source = 0, target = 0; target < pixels.length; source += 4, target += 2) {
    const rgb565 = ((rgba[source] >> 3) << 11) |
      ((rgba[source + 1] >> 2) << 5) |
      (rgba[source + 2] >> 3);
    pixels[target] = rgb565 & 0xff;
    pixels[target + 1] = rgb565 >> 8;
  }
  return pixels;
}

function fractureDrawCursor(context, cursor, sourceWidth, sourceHeight, rect) {
  if (!cursor?.visible || !Number.isFinite(cursor.x) || !Number.isFinite(cursor.y) ||
      !Number.isFinite(cursor.viewportWidth) || !Number.isFinite(cursor.viewportHeight) ||
      cursor.viewportWidth <= 0 || cursor.viewportHeight <= 0) {
    return false;
  }
  const sourceX = cursor.x * sourceWidth / cursor.viewportWidth;
  const sourceY = cursor.y * sourceHeight / cursor.viewportHeight;
  if (sourceX < rect.sx || sourceY < rect.sy ||
      sourceX >= rect.sx + rect.cropWidth || sourceY >= rect.sy + rect.cropHeight) {
    return false;
  }
  const x = rect.dx + (sourceX - rect.sx) * rect.drawWidth / rect.cropWidth;
  const y = rect.dy + (sourceY - rect.sy) * rect.drawHeight / rect.cropHeight;
  context.save();
  context.translate(Math.round(x), Math.round(y));
  context.beginPath();
  context.moveTo(0, 0);
  context.lineTo(0, 17);
  context.lineTo(4, 13);
  context.lineTo(7, 19);
  context.lineTo(10, 18);
  context.lineTo(7, 12);
  context.lineTo(13, 12);
  context.closePath();
  context.fillStyle = "#fff";
  context.strokeStyle = "#000";
  context.lineWidth = 1.5;
  context.lineJoin = "round";
  context.fill();
  context.stroke();
  context.restore();
  return true;
}

async function fracturePump(track, options, sendFrame, report, ended, cursorProvider) {
  if (typeof MediaStreamTrackProcessor !== "function") {
    throw new Error("This Chrome version has no MediaStreamTrackProcessor support.");
  }
  const processor = new MediaStreamTrackProcessor({ track, maxBufferSize: 1 });
  const reader = processor.readable.getReader();
  const canvas = new OffscreenCanvas(320, 240);
  const context = canvas.getContext("2d", { willReadFrequently: true, alpha: false });
  if (!context) throw new Error("Could not create the video frame canvas.");
  const baseCanvas = cursorProvider ? new OffscreenCanvas(320, 240) : null;
  const baseContext = baseCanvas?.getContext("2d", { alpha: false });
  if (cursorProvider && !baseContext) throw new Error("Could not create the cursor composition canvas.");
  context.imageSmoothingEnabled = true;
  context.imageSmoothingQuality = "medium";
  if (baseContext) {
    baseContext.imageSmoothingEnabled = true;
    baseContext.imageSmoothingQuality = "medium";
  }

  const minimumGap = 1000 / options.fps;
  const rgb565 = new Uint8Array(320 * 240 * 2);
  let lastSent = -Infinity;
  let sent = 0;
  let dropped = 0;
  let totalPostMs = 0;
  let postCount = 0;
  let lastReport = performance.now();
  let baseReady = false;
  let currentRect = null;
  let currentSourceWidth = 0;
  let currentSourceHeight = 0;
  let cursorVersion = cursorProvider?.version || 0;
  let readPromise = reader.read().then((result) => ({ type: "frame", result }));
  let cursorPromise = cursorProvider
    ? cursorProvider.waitForChange(cursorVersion).then((version) => ({ type: "cursor", version }))
    : null;

  async function sendCurrentFrame() {
    if (baseCanvas) context.drawImage(baseCanvas, 0, 0);
    const cursor = cursorProvider?.current || options.cursor;
    if (cursor) fractureDrawCursor(context, cursor, currentSourceWidth, currentSourceHeight, currentRect);
    const pixels = fractureToRGB565(context.getImageData(0, 0, 320, 240).data, rgb565);
    const began = performance.now();
    await sendFrame(pixels);
    totalPostMs += performance.now() - began;
    postCount++;
    sent++;
    if (performance.now() - lastReport >= 500) {
      lastReport = performance.now();
      report({ sent, dropped, avgPostMs: totalPostMs / postCount });
    }
  }

  try {
    while (true) {
      const event = cursorPromise ? await Promise.race([readPromise, cursorPromise]) : await readPromise;
      if (event.type === "cursor") {
        cursorVersion = event.version;
        cursorPromise = cursorProvider.waitForChange(cursorVersion)
          .then((version) => ({ type: "cursor", version }));
        if (!baseReady) continue;
        const wait = minimumGap - (performance.now() - lastSent);
        if (wait > 0) await new Promise((resolve) => setTimeout(resolve, wait));
        lastSent = performance.now();
        await sendCurrentFrame();
        continue;
      }
      const { value: frame, done } = event.result;
      if (done || !frame) break;
      readPromise = reader.read().then((result) => ({ type: "frame", result }));
      const now = performance.now();
      if (now - lastSent < minimumGap) {
        dropped++;
        frame.close();
        continue;
      }
      const sourceWidth = frame.displayWidth;
      const sourceHeight = frame.displayHeight;
      currentRect = fractureComputeRects(sourceWidth, sourceHeight, options.fit === "fill");
      currentSourceWidth = sourceWidth;
      currentSourceHeight = sourceHeight;
      const frameContext = baseContext || context;
      frameContext.fillStyle = "#000";
      frameContext.fillRect(0, 0, 320, 240);
      frameContext.drawImage(
        frame,
        currentRect.sx,
        currentRect.sy,
        currentRect.cropWidth,
        currentRect.cropHeight,
        currentRect.dx,
        currentRect.dy,
        currentRect.drawWidth,
        currentRect.drawHeight
      );
      frame.close();
      baseReady = true;
      lastSent = now;
      await sendCurrentFrame();
    }
  } finally {
    try {
      await reader.cancel();
    } catch {
      // The track may already have ended.
    }
    ended();
  }
  return { sent, dropped };
}
