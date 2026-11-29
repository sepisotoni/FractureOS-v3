// Drives host/ui.html in jsdom with a stubbed hub API.
// Run: cd tests/ui && npm i jsdom && node wallpaper-ui.test.js
const { JSDOM } = require("jsdom");
const fs = require("fs"), path = require("path");
const html = fs.readFileSync(path.join(__dirname, "../../host/ui.html"), "utf8");
const TOKEN = "a".repeat(64);
let failures = 0;
const check = (ok, name) => { console.log((ok ? "PASS " : "FAIL ") + name); if (!ok) failures++; };
const sleep = ms => new Promise(r => setTimeout(r, ms));

async function boot(url, state) {
  const calls = [];
  const dom = new JSDOM(html, {
    url, runScripts: "dangerously", pretendToBeVisual: true,
    beforeParse(w) {
      const ctx = new Proxy({}, { get: (t, k) => (k in t ? t[k] : () => ({ width: 0 })), set: (t, k, v) => { t[k] = v; return true; } });
      w.HTMLCanvasElement.prototype.getContext = () => ctx;
      w.HTMLCanvasElement.prototype.toDataURL = () => "data:image/png;base64,AAAA";
      w.scrollTo = () => {};
      w.fetch = async (p, init = {}) => {
        const body = init.body ? JSON.parse(init.body) : null;
        calls.push({ path: p, body, session: init.headers && init.headers["X-Fracture-Session"] });
        let out = "{}";
        if (p === "/wallpaper") {
          if (body && body.dry_run) out = JSON.stringify({ dry_run: true, active_preview: "data:image/png;base64,AAAA", config: body });
          else if (body && body.operation === "restore") { state.can_restore = false; out = JSON.stringify({ device_applied: true }); }
          else if (body && body.mode) { state.config = { ...body, applied: "k" }; state.can_restore = true; out = JSON.stringify({ device_applied: true, device_connected: true }); }
          else if (body && body.operation === "sync") out = JSON.stringify({ pushed: false, device_connected: true });
          else out = JSON.stringify(state);
        }
        if (p === "/command" && body?.command === "face-get" && state.faceData) out = JSON.stringify(state.faceData);
        if (p === "/command" && body?.command === "status" && state.status) out = JSON.stringify(state.status);
        if (p === "/integrations" && state.integrationSettings) {
          if (body) state.integrationSettings = body;
          out = JSON.stringify(state.integrationSettings);
        }
        return { ok: true, status: 200, text: async () => out };
      };
    },
  });
  await sleep(500);
  return { dom, calls, w: dom.window, d: dom.window.document };
}
const baseState = () => ({ config: { mode: "color", color: "000000", applied: "k" }, history: [], presets: [{ name: "p1.jpg", preview: "data:image/png;base64,AAAA" }, { name: "p2.jpg", preview: "data:image/png;base64,AAAA" }], pc_available: false, active_preview: "", can_restore: true, device_connected: true });
const visible = (d, sel) => { const e = d.querySelector(sel); return !!e && !e.hidden && e.closest("[hidden]") === null && e.closest(".view").classList.contains("active"); };

(async () => {
  // 1. structure
  let t = await boot("http://127.0.0.1/#" + TOKEN, baseState());
  check(!t.d.querySelector('[data-page="wallpaper"]'), "no top-level Wallpaper nav button");
  check(!!t.d.querySelector('.view[data-view="appearance"] [data-section-panel="wallpaper"] #cardWallpaper'), "wallpaper card lives inside Appearance");
  check(!t.d.querySelector('.view[data-view="wallpaper"]'), "old standalone wallpaper view removed");
  check(t.calls.some(c => c.session === TOKEN), "launch hash is used as the session token");
  check(!t.calls.some(c => c.path === "/wallpaper" && !c.body), "Overview skips the wallpaper gallery request");
  check(t.d.querySelectorAll("input[type=checkbox]:not([role=switch])").length === 0, "binary controls are labelled as switches");
  t.w.close();

  // 2. deep links
  for (const [url, label] of [
    ["http://127.0.0.1/?page=appearance/wallpaper#" + TOKEN, "launch ?page=appearance/wallpaper#token"],
    ["http://127.0.0.1/?page=wallpaper#" + TOKEN, "legacy launch ?page=wallpaper#token"],
  ]) {
    t = await boot(url, baseState());
    check(visible(t.d, "#cardWallpaper"), label + " opens the wallpaper section");
    check(t.calls.some(c => c.session === TOKEN), label + " keeps the session token");
    check(t.w.location.hash === "#appearance/wallpaper", label + " leaves a clean in-page route hash");
    t.w.close();
  }
  t = await boot("http://127.0.0.1/?page=appearance#" + TOKEN, baseState());
  check(!visible(t.d, "#cardWallpaper") && visible(t.d, "#face"), "?page=appearance opens Clock & faces");
  const beforePreset = t.calls.length;
  t.d.getElementById("presetAqua").click();
  check(t.d.getElementById("face").value === "aqua" && !t.d.getElementById("applyClockPreset").disabled,
    "A clock preset stages its appearance and enables Apply");
  check(!t.calls.slice(beforePreset).some(c => c.body && /^face |^theme |^face-set /.test(c.body.command || "")),
    "Browsing a clock preset never sends device writes");
  t.d.querySelector('.subtabs [data-section="wallpaper"]').click();
  check(visible(t.d, "#cardWallpaper") && t.w.location.hash === "#appearance/wallpaper", "Wallpaper tab click shows it and updates hash");
  t.w.location.hash = "#appearance/faces"; await sleep(100);
  check(visible(t.d, "#face"), "hashchange to #appearance/faces switches back");
  check(!t.d.querySelector("#wallpaperPresetsGrid img"), "Leaving Wallpaper releases the thumbnail elements");
  t.d.querySelector("[data-section-link]").click();
  check(visible(t.d, "#cardWallpaper"), "findable: link from Clock & faces reaches Wallpaper");
  t.w.close();

  // 3. staging is preview-only; apply is explicit
  const state = baseState();
  t = await boot("http://127.0.0.1/?page=appearance/wallpaper#" + TOKEN, state);
  const $ = id => t.d.getElementById(id);
  check($("applyWallpaper").disabled, "Apply disabled before any change");
  check($("restoreWallpaper").disabled === false, "Restore enabled when a previous selection exists");
  const before = t.calls.length;
  $("nextWallpaper").click();
  check($("wallpaperMode").value === "preset" && $("wallpaperChoice").selectedIndex === 2, "Next scrolls to the first preset");
  await sleep(700);
  const staged = t.calls.slice(before).filter(c => c.path === "/wallpaper" && c.body);
  check(staged.length > 0 && staged.every(c => c.body.dry_run === true), "staging sends only dry_run requests (" + staged.length + ")");
  check(staged.some(c => c.body.mode === "preset" && c.body.preset === "p1.jpg"), "dry run carries the chosen preset");
  check($("applyWallpaper").disabled === false && $("discardWallpaper").disabled === false, "Apply/Discard enabled after staging");
  check($("restoreWallpaper").disabled, "Restore disabled while changes are pending");
  check(/Preview only/.test($("wallpaperStatus").textContent), "status says preview only");
  $("applyWallpaper").click(); await sleep(400);
  const real = t.calls.filter(c => c.path === "/wallpaper" && c.body && c.body.mode && !c.body.dry_run);
  check(real.length === 1 && real[0].body.preset === "p1.jpg", "Apply sends exactly one real request");
  check($("applyWallpaper").disabled && /On your TomTom/.test($("wallpaperStatus").textContent), "after apply: clean state, status says on TomTom");
  $("restoreWallpaper").click(); await sleep(300);
  check(t.calls.some(c => c.body && c.body.operation === "restore"), "Restore sends operation=restore");
  t.w.close();

  // 4. discard
  t = await boot("http://127.0.0.1/?page=appearance/wallpaper#" + TOKEN, baseState());
  t.d.getElementById("wallpaperMode").value = "preset"; t.d.getElementById("wallpaperMode").dispatchEvent(new t.w.Event("change"));
  await sleep(500);
  const n = t.calls.filter(c => c.body && c.body.mode && !c.body.dry_run).length;
  t.d.getElementById("discardWallpaper").click(); await sleep(300);
  check(t.calls.filter(c => c.body && c.body.mode && !c.body.dry_run).length === n && t.d.getElementById("wallpaperMode").value === "color", "Discard reverts to saved selection without applying");
  t.w.close();

  const studioState = baseState();
  studioState.faceData = {
    face_id:"nunito", layout:"custom", date_x:120, date_y:19, date_scale:1, show_date:1,
    digit0:"101,42,55,88", digit1:"164,42,55,88", digit2:"101,130,55,88", digit3:"164,130,55,88",
    widget0:"0,8,208,96,23", widget1:"0,112,208,96,23", widget2:"0,216,208,96,23"
  };
  t = await boot("http://127.0.0.1/?page=appearance/faces#" + TOKEN, studioState);
  check($("studioEditor").hidden && !t.d.querySelector(".studio-handle"), "Face studio defers handles until opened");
  $("faceStudio").open = true;
  await sleep(100);
  check(!$("studioEditor").hidden && t.d.querySelectorAll(".studio-handle").length === 8, "Opening the studio loads device geometry");
  $("studioPart").selectedIndex = 5;
  $("studioPart").dispatchEvent(new t.w.Event("change"));
  $("studioType").value = "6";
  $("studioType").dispatchEvent(new t.w.Event("change"));
  const widget = t.d.querySelector('[aria-label="Widget 1"]');
  widget.focus();
  widget.dispatchEvent(new t.w.KeyboardEvent("keydown", {key:"ArrowRight", shiftKey:true}));
  check(!widget.hidden && $("studioX").value === "16", "A GPS widget can be enabled and moved with the keyboard");
  check(!t.calls.some(c => /^face-layout /.test(c.body?.command || "")), "Studio editing stages the layout without saving");
  $("applyFaceStudio").click();
  await sleep(100);
  const edits = t.calls.filter(c => /^face-layout /.test(c.body?.command || ""));
  check(edits.length === 1 && edits[0].body.command.startsWith("face-layout nunito ") &&
    edits[0].body.command.includes("|6,16,208,96,23|"), "Apply sends one layout update for the active device face");
  t.w.close();
  t = await boot("http://127.0.0.1/?page=appearance/studio#" + TOKEN, studioState);
  check($("faceStudio").open && visible(t.d, "#studioEditor") &&
    t.w.location.hash === "#appearance/studio", "The Windows shortcut opens the face studio directly");
  t.w.close();

  const notify = baseState();
  notify.integrationSettings = {
    weather:{enabled:false},
    notifications:{quiet_hours_enabled:true, quiet_start:"21:30", quiet_end:"06:45",
      allowed:["Mail","Calendar","Chat","System"], excluded:["News"]}
  };
  notify.status = {profile:"minimal", face:"nunito", theme:"teal", quiet_mode:2, quiet_action:2,
    quiet_start:1300, quiet_end:435, bedside_brightness:8, notification_seconds:10};
  t = await boot("http://127.0.0.1/?page=integrations/notifications#" + TOKEN, notify);
  check(visible(t.d,"#cardNotifications") && !visible(t.d,"#cardWeather"), "Notifications opens its own Integrations section");
  check($("allowedEditor").hidden && $("allowedSummary").textContent === "Mail, Calendar, Chat +1 more", "Allowed apps begin as a compact summary");
  $("editBlocked").click();
  $("notificationsExcluded").value = "News\nCalendar";
  $("doneBlocked").click();
  check($("blockedEditor").hidden && $("blockedSummary").textContent === "News, Calendar", "Done collapses the editor to the updated summary");
  $("quietHoursEnabled").click();
  check($("notificationQuietFields").disabled && $("quietHoursStart").value === "21:30", "Turning off Windows quiet hours disables the fields and keeps the times");
  $("saveNotifications").click();
  await sleep(140);
  check(!notify.integrationSettings.notifications.quiet_hours_enabled && notify.integrationSettings.notifications.quiet_start === "21:30" &&
    notify.integrationSettings.notifications.excluded.includes("Calendar"), "Saving retains the disabled schedule and the edited filters");
  t.w.close();
  t = await boot("http://127.0.0.1/?page=device/quiet#" + TOKEN, notify);
  check(visible(t.d,"#cardQuiet") && !visible(t.d,"#clockFormat"), "Device quiet hours opens separately from General");
  $("deviceQuietEnabled").click();
  check($("deviceQuietFields").disabled && $("deviceQuietMode").value === "2", "Turning off TomTom quiet hours keeps the selected behavior");
  $("saveQuiet").click();
  await sleep(140);
  check(t.calls.some(c => c.body?.command === "quiet-hours 0,1300,435,8,2"), "The TomTom quiet-hours save retains start, end, brightness and behavior");
  t.w.close();

  console.log(failures ? failures + " FAILED" : "ALL PASSED");
  process.exit(failures ? 1 : 0);
})();
