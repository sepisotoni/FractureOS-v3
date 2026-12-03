// Follow an existing player or exactly one visible replacement in the same page.
function fractureFindEpisodeVideo(previous, root) {
  const ready = (video) => {
    if (!video || !video.isConnected || video.ended || video.readyState < 2 || typeof video.captureStream !== "function") return false;
    const rect = video.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  };
  if (ready(previous)) return previous;
  const candidates = [...root.querySelectorAll("video")].filter(ready);
  return candidates.length === 1 ? candidates[0] : null;
}

function fractureSendVideoFrame(port, pixels) {
  return new Promise((resolve, reject) => {
    let settled = false;
    const finish = (complete) => {
      if (settled) return;
      settled = true;
      clearTimeout(timeout);
      port.onMessage.removeListener(onResult);
      port.onDisconnect.removeListener(onDisconnect);
      complete();
    };
    const onResult = (result) => {
      if (result?.type !== "FRAME_RESULT") return;
      finish(() => {
        if (result.ok) resolve();
        else reject(new Error(result.error || "The host rejected a video frame."));
      });
    };
    const onDisconnect = () => finish(() => reject(new Error("The video capture connection closed.")));
    const timeout = setTimeout(() => {
      finish(() => reject(new Error("Timed out sending a video frame.")));
    }, 15000);

    try {
      port.onMessage.addListener(onResult);
      port.onDisconnect.addListener(onDisconnect);
      port.postMessage({ type: "FRAME", data: fractureBytesToBase64(pixels) });
    } catch (error) {
      finish(() => reject(error));
    }
  });
}

(() => {
  if (globalThis.fractureVideoCaptureInstalled) return;

  let fractureLastVideo = null;
  let fractureVideoStream = null;
  let fractureVideoPort = null;
  let fractureVideoPump = null;
  let fractureLastContextPoint = null;
  let fractureSelectedVideo = null;

  document.addEventListener("contextmenu", (event) => {
    fractureLastContextPoint = { x: event.clientX, y: event.clientY };
    const path = typeof event.composedPath === "function" ? event.composedPath() : [event.target];
    fractureLastVideo = path.find((node) => node instanceof HTMLVideoElement) || null;
  }, true);

  function fractureVideoForContext(srcUrl) {
    if (fractureLastVideo?.isConnected) return fractureLastVideo;
    if (fractureLastContextPoint) {
      const target = document.elementFromPoint(fractureLastContextPoint.x, fractureLastContextPoint.y);
      if (target instanceof HTMLVideoElement) return target;
      const video = target?.closest?.("video");
      if (video) return video;
    }
    if (srcUrl) {
      const match = [...document.querySelectorAll("video")].find((video) =>
        video.currentSrc === srcUrl || video.src === srcUrl
      );
      if (match) return match;
    }
    const videos = document.querySelectorAll("video");
    if (videos.length === 1) return videos[0];
    return null;
  }

  function fractureStopVideo() {
    const port = fractureVideoPort;
    fractureVideoPort = null;
    if (port) port.disconnect();
    if (fractureVideoStream) {
      fractureVideoStream.getTracks().forEach((track) => track.stop());
      fractureVideoStream = null;
    }
    fractureVideoPump = null;
    fractureSelectedVideo = null;
    return { ok: true };
  }

  chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
    if (message?.type === "PREPARE_VIDEO") {
      try {
        const video = fractureVideoForContext(message.srcUrl);
        if (!video) {
          sendResponse({ ok: false, error: "No matching video element was found. Enable site access, reload the page, and right-click the video again." });
          return false;
        }
        if (typeof video.captureStream !== "function") {
          sendResponse({ ok: false, error: "This browser does not support capturing this video element." });
          return false;
        }
        const stream = video.captureStream();
        if (!stream.getVideoTracks().length) {
          stream.getTracks().forEach((track) => track.stop());
          sendResponse({ ok: false, error: "The video has no capturable video track." });
          return false;
        }
        fractureStopVideo();
        fractureVideoStream = stream;
        fractureSelectedVideo = video;
        sendResponse({ ok: true });
      } catch (error) {
        sendResponse({
          ok: false,
          error: `This video cannot be captured. Protected or cross-origin media may be unavailable. ${error.message || error}`
        });
      }
      return false;
    }
    if (message?.type === "BEGIN_VIDEO") {
      if (!fractureVideoStream) {
        sendResponse({ ok: false, error: "The video capture expired. Right-click the video and try again." });
        return false;
      }
      const captureId = message.captureId;
      fractureVideoPort = chrome.runtime.connect({ name: `video-capture:${captureId}` });
      const port = fractureVideoPort;
      port.onDisconnect.addListener(() => {
        if (fractureVideoPort !== port) return;
        fractureVideoPort = null;
        if (fractureVideoStream) fractureVideoStream.getTracks().forEach((item) => item.stop());
        fractureVideoStream = null;
        fractureSelectedVideo = null;
        fractureVideoPump = null;
      });
      // Keep the hub session alive while the same page advances episodes.
      // Only follow the selected element, or a single unambiguous visible
      // replacement in the same document. Navigation still ends the share.
      fractureVideoPump = (async () => {
        while (fractureVideoPort === port && fractureVideoStream) {
          const track = fractureVideoStream.getVideoTracks()[0];
          const watch = setInterval(() => {
            if (!fractureSelectedVideo?.isConnected || fractureSelectedVideo.ended) track.stop();
          }, 500);
          try {
            await fracturePump(track, { fps: message.fps, fit: message.fit },
              (pixels) => fractureSendVideoFrame(port, pixels), () => {}, () => {});
          } finally {
            clearInterval(watch);
          }
          if (fractureVideoPort !== port) return;
          fractureVideoStream.getTracks().forEach((item) => item.stop());
          fractureVideoStream = null;
          const deadline = Date.now() + 30000;
          while (fractureVideoPort === port && Date.now() < deadline) {
            await new Promise((resolve) => setTimeout(resolve, 500));
            if (fractureVideoPort !== port) return;
            const candidate = fractureFindEpisodeVideo(fractureSelectedVideo, document);
            if (!candidate) continue;
            try {
              const stream = candidate.captureStream();
              const nextTrack = stream.getVideoTracks()[0];
              if (!nextTrack || nextTrack.readyState === "ended") {
                stream.getTracks().forEach((item) => item.stop());
                continue;
              }
              fractureSelectedVideo = candidate;
              fractureVideoStream = stream;
              break;
            } catch {
              // A player can temporarily reject capture while changing source.
            }
          }
          if (!fractureVideoStream && fractureVideoPort === port) {
            await chrome.runtime.sendMessage({ type: "VIDEO_ENDED", captureId }).catch(() => {});
            return;
          }
        }
      })().catch((error) => {
        if (fractureVideoPort !== port) return;
        try {
          port.postMessage({ type: "VIDEO_ERROR", error: error.message || String(error) });
        } catch {
          // The background's onDisconnect handler owns cleanup for a closed port.
        }
      });
      sendResponse({ ok: true });
      return false;
    }
    if (message?.type === "STOP_VIDEO") {
      sendResponse(fractureStopVideo());
      return false;
    }
    return false;
  });

  globalThis.fractureVideoCaptureInstalled = true;
})();
