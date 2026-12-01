(() => {
  if (globalThis.fractureVideoCaptureInstalled) return;

  let fractureLastVideo = null;
  let fractureVideoStream = null;
  let fractureVideoPort = null;
  let fractureVideoPump = null;
  let fractureLastContextPoint = null;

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
    if (fractureVideoPort) {
      fractureVideoPort.disconnect();
      fractureVideoPort = null;
    }
    if (fractureVideoStream) {
      fractureVideoStream.getTracks().forEach((track) => track.stop());
      fractureVideoStream = null;
    }
    fractureVideoPump = null;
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
      const track = fractureVideoStream.getVideoTracks()[0];
      fractureVideoPort = chrome.runtime.connect({ name: "video-capture" });
      const port = fractureVideoPort;
      const sendFrame = (pixels) => new Promise((resolve, reject) => {
        const timeout = setTimeout(() => {
          port.onMessage.removeListener(onResult);
          reject(new Error("Timed out sending a video frame."));
        }, 15000);
        const onResult = (result) => {
          if (result?.type !== "FRAME_RESULT") return;
          clearTimeout(timeout);
          port.onMessage.removeListener(onResult);
          if (result.ok) resolve();
          else reject(new Error(result.error || "The host rejected a video frame."));
        };
        port.onMessage.addListener(onResult);
        port.postMessage({ type: "FRAME", data: fractureBytesToBase64(pixels) });
      });
      fractureVideoPump = fracturePump(
        track,
        { fps: message.fps, fit: message.fit },
        sendFrame,
        () => {},
        () => chrome.runtime.sendMessage({ type: "VIDEO_ENDED" }).catch(() => {})
      ).catch((error) => {
        port.postMessage({ type: "VIDEO_ERROR", error: error.message || String(error) });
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
