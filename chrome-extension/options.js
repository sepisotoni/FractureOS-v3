const HOST = "http://127.0.0.1:47832";
const VIDEO_PERMISSION_ORIGINS = ["http://*/*", "https://*/*"];
const $ = (id) => document.getElementById(id);

function showStatus(text, state) {
  $("status").textContent = text;
  if (state) $("connection").dataset.state = state;
}

function pairError(error, status = 0) {
  if (status === 401) return "That code is incorrect, expired, or already used. Generate a fresh code in FractureOS > Forwarding > Chrome extension pairing.";
  if (status === 403) return "Chrome blocked the pairing request. Reload the extension from chrome://extensions and try again.";
  if (/failed to fetch|networkerror|load failed|connection refused/i.test(error?.message || "")) {
    return "Could not reach the local FractureOS service. Keep the Windows app open and allow local-network access if your browser asks.";
  }
  if (status) return `The local service did not complete pairing (HTTP ${status}). ${error?.message?.slice(0, 180) || "Retry from FractureOS > Forwarding > Chrome extension pairing."}`;
  return error?.message || "Could not pair with FractureOS.";
}

async function refreshPermission() {
  $("videoAccess").checked = await chrome.permissions.contains({ origins: VIDEO_PERMISSION_ORIGINS });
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

async function refreshConnection() {
  $("connection").textContent = "Checking FractureOS…";
  $("connection").dataset.state = "checking";
  try {
    const result = await chrome.runtime.sendMessage({ type: "GET_STATUS" });
    const states = {
      ready: "Connected · ready to share",
      sharing: "Connected · currently forwarding",
      busy: "Connected · another screen share is active",
      unpaired: result?.error || "FractureOS is running · pair this extension",
      offline: result?.error || "Could not reach the FractureOS app",
      error: `Last sharing error · ${result?.message || "see the extension popup for details"}`
    };
    $("connection").textContent = states[result?.state] || result?.error || "Could not check the connection.";
    $("connection").dataset.state = result?.state || "offline";
  } catch (error) {
    $("connection").textContent = pairError(error);
    $("connection").dataset.state = "offline";
  }
}

async function loadOptions() {
  try {
    const saved = await chrome.storage.local.get({ fit: "fit", detail: "balanced", fps: 15, includeCaptions: false });
    $("fit").value = saved.fit;
    $("detail").value = saved.detail;
    $("fps").value = String(saved.fps);
    $("includeCaptions").checked = saved.includeCaptions === true;
    await Promise.all([refreshPermission(), refreshConnection()]);
  } catch (error) {
    showStatus(`Could not load extension settings: ${error.message || error}`);
  }
}

$("pair").addEventListener("click", async () => {
  const code = $("pairingCode").value.trim().toUpperCase().replace(/[-\s]/g, "");
  if (!/^[A-HJ-NP-Z2-9]{10}$/.test(code)) {
    showStatus("Enter the 10-character code from FractureOS > Forwarding > Chrome extension pairing.");
    $("pairingCode").focus();
    return;
  }
  const button = $("pair");
  button.disabled = true;
  showStatus("Pairing securely with the Windows app…", "checking");
  try {
    const response = await fetch(`${HOST}/pair`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ code }),
      cache: "no-store"
    });
    if (!response.ok) {
      const message = (await response.text()).trim().slice(0, 180);
      throw Object.assign(new Error(message || `FractureOS returned HTTP ${response.status}.`), { status: response.status });
    }
    let result;
    try {
      result = await response.json();
    } catch {
      throw new Error("The local FractureOS host returned an invalid pairing response. Confirm the Windows app is running and retry.");
    }
    if (!/^[0-9a-f]{64}$/.test(result.token || "")) throw new Error("FractureOS returned an invalid pairing response.");
    await chrome.storage.local.set({ sessionToken: result.token });
    await chrome.storage.local.remove("pairingCode");
    $("pairingCode").value = "";
    showStatus("Paired successfully. The one-time code has been discarded.", "ready");
    await refreshConnection();
  } catch (error) {
    showStatus(pairError(error, error.status), error.status === 401 ? "unpaired" : "offline");
  } finally {
    button.disabled = false;
  }
});

$("test").addEventListener("click", async () => {
  const button = $("test");
  button.disabled = true;
  showStatus("Testing the Windows app and hub…", "checking");
  try {
    const result = await chrome.runtime.sendMessage({ type: "TEST_CONNECTION" });
    showStatus(result?.ok
      ? result.state === "busy" ? "Connected, but another screen share is active." : "Connection works. The hub is reachable."
      : result?.error || "Could not connect to FractureOS.", result?.state || "offline");
    await refreshConnection();
  } catch (error) {
    showStatus(pairError(error));
  } finally {
    button.disabled = false;
  }
});

$("disconnect").addEventListener("click", async () => {
  const button = $("disconnect");
  button.disabled = true;
  try {
    let result = await chrome.runtime.sendMessage({ type: "DISCONNECT" });
    if (result?.confirmation) {
      const dialog = $("disconnectDialog");
      const confirmed = await new Promise((resolve) => {
        const listeners = new AbortController();
        const finish = (shouldDisconnect) => {
          listeners.abort();
          dialog.close();
          resolve(shouldDisconnect);
        };
        dialog.addEventListener("submit", (event) => {
          event.preventDefault();
          finish(event.submitter?.value === "disconnect");
        }, { signal: listeners.signal });
        dialog.addEventListener("cancel", (event) => {
          event.preventDefault();
          finish(false);
        }, { signal: listeners.signal });
        dialog.showModal();
      });
      if (!confirmed) return;
      result = await chrome.runtime.sendMessage({ type: "DISCONNECT", confirmed: true });
    }
    if (!result?.ok) throw new Error(result?.error || "Could not revoke pairing.");
    showStatus(result.message || "Extension disconnected.", "unpaired");
    await refreshConnection();
  } catch (error) {
    showStatus(pairError(error), "offline");
  } finally {
    button.disabled = false;
  }
});

$("save").addEventListener("click", async () => {
  try {
    await chrome.storage.local.set({
      fit: $("fit").value,
      detail: $("detail").value,
      fps: Number($("fps").value),
      includeCaptions: $("includeCaptions").checked
    });
    showStatus("Picture settings saved.");
  } catch (error) {
    showStatus(`Could not save settings: ${error.message || error}`);
  }
});

$("videoAccess").addEventListener("change", async () => {
  const checkbox = $("videoAccess");
  try {
    if (checkbox.checked) {
      const granted = await chrome.permissions.request({ origins: VIDEO_PERMISSION_ORIGINS });
      if (!granted) {
        checkbox.checked = false;
        showStatus("Site access was not granted; tab and screen sharing still work.");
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
      showStatus(failed
        ? `Video capture is enabled. Reload ${failed} restricted open tab(s) before using the video menu.`
        : "Right-click video capture is enabled.");
    } else {
      await chrome.runtime.sendMessage({ type: "STOP_VIDEO" });
      const registered = await chrome.scripting.getRegisteredContentScripts({ ids: ["fracture-video-capture"] });
      if (registered.length) await chrome.scripting.unregisterContentScripts({ ids: ["fracture-video-capture"] });
      await chrome.permissions.remove({ origins: VIDEO_PERMISSION_ORIGINS });
      showStatus("Video capture is disabled.");
    }
  } catch (error) {
    await refreshPermission();
    showStatus(`Could not update video access: ${error.message || error}`);
  }
});

loadOptions();
