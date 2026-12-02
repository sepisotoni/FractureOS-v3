const statusElement = document.getElementById("status");
const warningElement = document.getElementById("warning");
const confirmButton = document.getElementById("confirm");
const cancelButton = document.getElementById("cancel");
const requestId = new URLSearchParams(location.search).get("id");

async function send(type) {
  if (!requestId) throw new Error("This stream-switch request is no longer available.");
  const result = await chrome.runtime.sendMessage({ type, id: requestId });
  if (!result?.ok) throw new Error(result?.error || "Could not switch the TomTom stream.");
  return result;
}

async function load() {
  try {
    const result = await send("GET_OVERRIDE_PROMPT");
    const names = { tab: "Chrome tab", desktop: "screen or window", video: "Chrome video" };
    warningElement.textContent = `The TomTom is occupied by another screen share. If you continue with this ${names[result.mode] || "source"}, the current stream will stop and be replaced. Continue only if you are sure.`;
    warningElement.hidden = false;
    statusElement.textContent = "Review the warning before switching.";
    confirmButton.disabled = false;
  } catch (error) {
    statusElement.textContent = error.message || String(error);
    warningElement.hidden = true;
  }
}

confirmButton.addEventListener("click", async () => {
  confirmButton.disabled = true;
  cancelButton.disabled = true;
  statusElement.textContent = "Switching the stream…";
  try {
    await send("CONFIRM_OVERRIDE");
    statusElement.textContent = "The new stream is starting.";
    window.close();
  } catch (error) {
    statusElement.textContent = error.message || String(error);
    confirmButton.disabled = false;
    cancelButton.disabled = false;
  }
});

cancelButton.addEventListener("click", async () => {
  try {
    await send("CANCEL_OVERRIDE");
  } finally {
    window.close();
  }
});

load();
