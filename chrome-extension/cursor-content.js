(() => {
  if (globalThis.fractureCursorCaptureInstalled) return;

  let latest = null;
  let lastSent = 0;
  let timer = 0;

  function sendLatest() {
    timer = 0;
    lastSent = performance.now();
    chrome.runtime.sendMessage({ target: "offscreen", type: "CURSOR", cursor: latest }).catch(() => {});
  }

  function queue(cursor) {
    latest = cursor;
    if (timer) return;
    const delay = Math.max(0, 33 - (performance.now() - lastSent));
    timer = setTimeout(sendLatest, delay);
  }

  function onPointerMove(event) {
    if (event.pointerType === "touch") return;
    queue({
      visible: true,
      x: event.clientX,
      y: event.clientY,
      viewportWidth: window.innerWidth,
      viewportHeight: window.innerHeight
    });
  }

  function onPointerOut(event) {
    if (event.relatedTarget === null) queue({ visible: false });
  }

  function onVisibilityChange() {
    if (document.visibilityState === "hidden") queue({ visible: false });
  }

  function stop(message) {
    if (message?.type !== "STOP_CURSOR") return;
    if (timer) clearTimeout(timer);
    window.removeEventListener("pointermove", onPointerMove, true);
    window.removeEventListener("blur", onVisibilityChange);
    document.removeEventListener("mouseout", onPointerOut, true);
    document.removeEventListener("visibilitychange", onVisibilityChange);
    chrome.runtime.onMessage.removeListener(stop);
    globalThis.fractureCursorCaptureInstalled = false;
  }

  window.addEventListener("pointermove", onPointerMove, { capture: true, passive: true });
  window.addEventListener("blur", onVisibilityChange);
  document.addEventListener("mouseout", onPointerOut, true);
  document.addEventListener("visibilitychange", onVisibilityChange);
  chrome.runtime.onMessage.addListener(stop);
  globalThis.fractureCursorCaptureInstalled = true;
})();
