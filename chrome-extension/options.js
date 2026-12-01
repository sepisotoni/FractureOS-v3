const HOST = "http://127.0.0.1:47832";
const VIDEO_PERMISSION_ORIGINS = ["http://*/*", "https://*/*"];
const $ = (id) => document.getElementById(id);

async function refreshPermission() {
  $("videoAccess").checked = await chrome.permissions.contains({ origins: VIDEO_PERMISSION_ORIGINS });
}

async function loadOptions() {
  const saved = await chrome.storage.local.get({
    endpoint: HOST,
    pairingCode: "",
    fit: "fit",
    detail: "balanced",
    fps: 15
  });
  $("endpoint").value = saved.endpoint;
  $("pairingCode").value = saved.pairingCode;
  $("fit").value = saved.fit;
  $("detail").value = saved.detail;
  $("fps").value = String(saved.fps);
  await refreshPermission();
}

async function registerVideoCapture() {
  const registered = await chrome.scripting.getRegisteredContentScripts({ ids: ["fracture-video-capture"] });
  if (!registered.length) {
    await chrome.scripting.registerContentScripts([{
      id: "fracture-video-capture",
      matches: VIDEO_PERMISSION_ORIGINS,
      allFrames: true,
      runAt: "document_start",
      persistAcrossSessions: true,
      js: ["capture-core.js", "video-content.js"]
    }]);
  }
}

$("save").addEventListener("click", async () => {
  const endpoint = $("endpoint").value.trim().replace(/\/+$/, "");
  const pairingCode = $("pairingCode").value.trim();
  if (endpoint !== HOST) {
    $("status").textContent = "Host must be the local FractureOS extension endpoint.";
    return;
  }
  if (!/^[0-9a-f]{64}$/.test(pairingCode)) {
    $("status").textContent = "Pairing code must be the 64-character code printed by `fracture chrome pair`.";
    return;
  }
  await chrome.storage.local.set({
    endpoint,
    pairingCode,
    fit: $("fit").value,
    detail: $("detail").value,
    fps: Number($("fps").value)
  });
  $("status").textContent = "Options saved.";
});

$("test").addEventListener("click", async () => {
  $("status").textContent = "Checking the local host…";
  const result = await chrome.runtime.sendMessage({ type: "TEST_CONNECTION" });
  $("status").textContent = result?.ok
    ? "Paired. The hub is reachable and no other screen share is active."
    : result?.error || "Could not reach the FractureOS host.";
});

$("videoAccess").addEventListener("change", async () => {
  const checkbox = $("videoAccess");
  try {
    if (checkbox.checked) {
      const granted = await chrome.permissions.request({ origins: VIDEO_PERMISSION_ORIGINS });
      if (!granted) {
        checkbox.checked = false;
        $("status").textContent = "Site access was not granted; tab sharing still works.";
        return;
      }
      await registerVideoCapture();
      const tabs = await chrome.tabs.query({ url: VIDEO_PERMISSION_ORIGINS });
      let failed = 0;
      for (const tab of tabs) {
        if (tab.id === undefined) continue;
        try {
          await chrome.scripting.executeScript({
            target: { tabId: tab.id, allFrames: true },
            files: ["capture-core.js", "video-content.js"]
          });
        } catch {
          failed++;
        }
      }
      $("status").textContent = failed
        ? `Video capture is enabled. Reload ${failed} restricted open tab(s) before using the video menu.`
        : "Right-click video capture is enabled.";
    } else {
      await chrome.runtime.sendMessage({ type: "STOP_VIDEO" });
      const registered = await chrome.scripting.getRegisteredContentScripts({ ids: ["fracture-video-capture"] });
      if (registered.length) await chrome.scripting.unregisterContentScripts({ ids: ["fracture-video-capture"] });
      await chrome.permissions.remove({ origins: VIDEO_PERMISSION_ORIGINS });
      $("status").textContent = "Video capture is disabled.";
    }
  } catch (error) {
    await refreshPermission();
    $("status").textContent = `Could not update video access: ${error.message || error}`;
  }
});

loadOptions();
