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

function fractureToRGB565(rgba) {
  const pixels = new Uint8Array((rgba.length / 4) * 2);
  for (let source = 0, target = 0; target < pixels.length; source += 4, target += 2) {
    const rgb565 = ((rgba[source] >> 3) << 11) |
      ((rgba[source + 1] >> 2) << 5) |
      (rgba[source + 2] >> 3);
    pixels[target] = rgb565 & 0xff;
    pixels[target + 1] = rgb565 >> 8;
  }
  return pixels;
}

async function fracturePump(track, options, sendFrame, report, ended) {
  if (typeof MediaStreamTrackProcessor !== "function") {
    throw new Error("This Chrome version has no MediaStreamTrackProcessor support.");
  }
  const processor = new MediaStreamTrackProcessor({ track, maxBufferSize: 1 });
  const reader = processor.readable.getReader();
  const canvas = new OffscreenCanvas(320, 240);
  const context = canvas.getContext("2d", { willReadFrequently: true, alpha: false });
  if (!context) throw new Error("Could not create the video frame canvas.");
  context.imageSmoothingEnabled = true;
  context.imageSmoothingQuality = "medium";

  const minimumGap = 1000 / options.fps;
  let lastSent = -Infinity;
  let sent = 0;
  let dropped = 0;
  let totalPostMs = 0;
  let postCount = 0;
  let lastReport = performance.now();
  try {
    while (true) {
      const { value: frame, done } = await reader.read();
      if (done || !frame) break;
      const now = performance.now();
      if (now - lastSent < minimumGap) {
        dropped++;
        frame.close();
        continue;
      }
      const rect = fractureComputeRects(frame.displayWidth, frame.displayHeight, options.fit === "fill");
      context.fillStyle = "#000";
      context.fillRect(0, 0, 320, 240);
      context.drawImage(
        frame,
        rect.sx,
        rect.sy,
        rect.cropWidth,
        rect.cropHeight,
        rect.dx,
        rect.dy,
        rect.drawWidth,
        rect.drawHeight
      );
      frame.close();

      const pixels = fractureToRGB565(context.getImageData(0, 0, 320, 240).data);
      lastSent = now;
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
