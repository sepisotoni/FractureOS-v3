package main

// Native Win32/GDI dashboard. The tray starts the window on demand and the
// window thread releases its controls and renderer on close.
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var gdi32 = syscall.NewLazyDLL("gdi32.dll")

const (
	wmWallpaperPreview = 0x8005
	wmAddonAction      = 0x8007
)

type winRect struct{ Left, Top, Right, Bottom int32 }
type winPoint struct{ X, Y int32 }
type winMinMaxInfo struct {
	Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize winPoint
}
type winDrawItem struct {
	Type, ID, Item, Action, State uint32
	Window, DC                    uintptr
	Rect                          winRect
	Data                          uintptr
}
type winPaint struct {
	DC                 uintptr
	Erase              int32
	Rect               winRect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type dashboardStatus struct {
	Menu               int    `json:"menu"`
	NoticeSeconds      int    `json:"notification_seconds"`
	MenuTimeout        int    `json:"menu_timeout"`
	TemperaturePC      bool   `json:"cpu_temp_pc"`
	TemperatureCPU     int    `json:"cpu_temp_tenths"`
	Version            string `json:"version"`
	ConfiguredProfile  string `json:"configured_profile"`
	Profile            string `json:"profile"`
	Face               string `json:"face"`
	Theme              string `json:"theme"`
	DynamicBrightness  *bool  `json:"dynamic_brightness"`
	Brightness         int    `json:"brightness"`
	Offset             int    `json:"offset"`
	Timer              int    `json:"timer_seconds"`
	CPU                int    `json:"cpu"`
	RAM                int    `json:"ram"`
	Disk               int    `json:"disk"`
	Traffic            int    `json:"traffic"`
	WeatherLive        bool   `json:"weather_live"`
	WeatherCode        int    `json:"weather_code"`
	Temperature        int    `json:"temperature_tenths"`
	Unusual            bool   `json:"weather_unusual"`
	WeatherWarning     int    `json:"weather_warning"`
	WeatherAhead       int    `json:"weather_ahead"`
	ClockFormat        *int   `json:"clock_format"`
	Muted              *int   `json:"muted"`
	QuietMode          int    `json:"quiet_mode"`
	QuietAction        int    `json:"quiet_action"`
	QuietStart         int    `json:"quiet_start"`
	QuietEnd           int    `json:"quiet_end"`
	BedsideBrightness  int    `json:"bedside_brightness"`
	NotificationsMuted bool   `json:"notifications_muted"`
	Telemetry          int    `json:"telemetry"`
	Weather            int    `json:"weather"`
	Notifications      int    `json:"notifications"`
	Media              int    `json:"media_enabled"`
	Appearance         int    `json:"appearance"`
}

type dashboardToggle struct {
	label string
	on    bool
}

type dashboardGalleryResult struct {
	gallery    nativeWallpaperCatalog
	frame      []byte
	problem    string
	generation int
	loaded     bool
}

type dashboardCaption struct {
	text        string
	x, y, width int
}

var dashboardWindowHandler func(uintptr, uint32, uintptr, uintptr) uintptr
var dashboardWindowProc = syscall.NewCallback(func(window uintptr, message uint32, wparam, lparam uintptr) uintptr {
	if dashboardWindowHandler != nil {
		return dashboardWindowHandler(window, message, wparam, lparam)
	}
	result, _, _ := user32.NewProc("DefWindowProcW").Call(window, uintptr(message), wparam, lparam)
	return result
})

func runDashboard(trayContext context.Context, forwarding *windowsForwarding) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	windowCtx, cancel := context.WithCancel(trayContext)
	defer cancel()
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	brandIcon := appIcon(instance)
	color := func(r, g, b uintptr) uintptr { return r | g<<8 | b<<16 }
	bg := color(25, 25, 27)
	surface := color(35, 34, 36)
	raised := color(46, 44, 47)
	highlight := color(245, 181, 127)
	highlightBrush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(highlight)
	defer gdi32.NewProc("DeleteObject").Call(highlightBrush)
	inputBg := color(30, 29, 32)
	primaryBg := color(65, 47, 40)
	borderCol := color(72, 66, 64)
	foreground := color(248, 239, 229)
	muted := color(191, 179, 170)
	accent := color(247, 190, 145)
	brush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(bg)
	defer gdi32.NewProc("DeleteObject").Call(brush)
	cardBrush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(surface)
	defer gdi32.NewProc("DeleteObject").Call(cardBrush)
	raisedBrush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(raised)
	defer gdi32.NewProc("DeleteObject").Call(raisedBrush)
	inputBrush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(inputBg)
	defer gdi32.NewProc("DeleteObject").Call(inputBrush)
	primaryBrush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(primaryBg)
	defer gdi32.NewProc("DeleteObject").Call(primaryBrush)
	borderPen, _, _ := gdi32.NewProc("CreatePen").Call(0, 1, borderCol)
	defer gdi32.NewProc("DeleteObject").Call(borderPen)
	accentPen, _, _ := gdi32.NewProc("CreatePen").Call(0, 1, accent)
	defer gdi32.NewProc("DeleteObject").Call(accentPen)
	iconPen, _, _ := gdi32.NewProc("CreatePen").Call(0, 2, accent)
	defer gdi32.NewProc("DeleteObject").Call(iconPen)
	font := func(height, weight int32) uintptr {
		v, _, _ := gdi32.NewProc("CreateFontW").Call(uintptr(height), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
		return v
	}
	normal := font(-17, 400)
	navFont := font(-14, 600)
	sectionFont := font(-22, 600)
	titleFont := font(-30, 600)
	clockFont := font(-66, 600)
	defer gdi32.NewProc("DeleteObject").Call(normal)
	defer gdi32.NewProc("DeleteObject").Call(navFont)
	defer gdi32.NewProc("DeleteObject").Call(sectionFont)
	defer gdi32.NewProc("DeleteObject").Call(titleFont)
	defer gdi32.NewProc("DeleteObject").Call(clockFont)
	var hwnd uintptr
	var children []uintptr
	var scrollY int
	var menuOpen bool
	var smallWindow bool
	clippedTop := map[uintptr]int{}
	laidOutPage := -1
	childBounds := map[uintptr]dashboardBounds{}
	editChrome := map[uintptr]bool{}
	var captions []dashboardCaption
	editorFields := map[uintptr]bool{}
	fields := map[int]uintptr{}
	pageIndex := 0
	noticeSection, noticeEditor := 0, 0
	var screenSources []windowsMirrorSource
	var audioOutputs []AudioDevice
	var renderer homeRenderer
	defer renderer.close()
	var preview, clockPreview homePreviewPacket
	var clockPreviewError string
	var wallpaperView, settingsSample bool
	var previewHint string
	var sampleOnly bool
	var pairingDetails, profileChanged bool
	var selectedProfile string
	var editorScroll, wheelDelta int
	var gallery nativeWallpaperCatalog
	var galleryFrame []byte
	var galleryNote string
	var galleryCancel context.CancelFunc
	var galleryGeneration int
	var galleryResult *dashboardGalleryResult
	toggles := map[int]dashboardToggle{}
	var placeResults []weatherLocation
	var placeSearchComplete bool
	var discoveredHub, discoveryOriginal string
	var displayedPlaces []weatherLocation
	previewVisible := true
	previewGeneration := 0
	previewCtx, previewCancel := context.WithCancel(windowCtx)
	defer previewCancel()
	timerTicks := 0
	c, err := readConfig()
	if err != nil {
		return err
	}
	integrations := IntegrationSettings{Weather: defaultWeather()}
	var addonState map[string]installedAddon
	demoAddons := map[string]installedAddon{}
	var addonPreview, addonPending bool
	var addonSelected, addonProblem, addonNote, demoPalette string
	var demoTimerEnd time.Time
	type addonResult struct {
		changed bool
		message string
		// replace holds a start request waiting for "replace the countdown?".
		replace *addonRequest
		done    string
	}
	var addonResponse addonResult
	var appsLoaded, waitingForApps bool
	var appsRevision, displayedAppsRevision uint64
	var visibleApps []dashboardApp
	cataloguePage := dashboardAppsPage
	appStart := 0
	var state dashboardStatus
	var mu sync.Mutex
	busy := false
	var refreshing bool
	var actionSerial uint64
	alive := true
	message := "Connecting to your hub..."
	lastSuccess := time.Time{}
	setHomePreviewVisible := func(show bool) bool {
		mu.Lock()
		defer mu.Unlock()
		if show == previewVisible {
			return false
		}
		previewVisible = show
		previewGeneration++
		if show {
			previewCtx, previewCancel = context.WithCancel(windowCtx)
		} else {
			previewCancel()
			preview = homePreviewPacket{}
		}
		return true
	}
	invalidate := func() { user32.NewProc("InvalidateRect").Call(hwnd, 0, 0) }
	async := func(job func() (string, error)) {
		mu.Lock()
		if busy {
			mu.Unlock()
			return
		}
		busy = true
		actionSerial++
		mu.Unlock()
		go func() {
			result, e := job()
			mu.Lock()
			if e != nil {
				message = e.Error()
			} else if result != "" {
				message = result
			}
			busy = false
			ok := alive
			mu.Unlock()
			if ok {
				user32.NewProc("PostMessageW").Call(hwnd, 0x8002, 0, 0)
			}
		}()
	}
	refresh := func() {
		mu.Lock()
		if busy || refreshing || !alive {
			mu.Unlock()
			return
		}
		refreshing = true
		serial := actionSerial
		wantPreview, generation, previous, reqCtx := previewVisible, previewGeneration, preview, previewCtx
		mu.Unlock()
		// Polling is expendable. A slow artwork fetch must never consume
		// the action slot or overwrite the result of a newer edit.
		go func() {
			conf, err := readConfig()
			var next dashboardStatus
			var packet homePreviewPacket
			if err == nil {
				var out string
				out, err = hubCallContext(windowCtx, conf, "status")
				if err == nil {
					err = json.Unmarshal([]byte(out), &next)
				}
			}
			var previewErr error
			if err == nil && wantPreview {
				packet, previewErr = fetchHomePreviewContext(reqCtx, conf, previous)
			}
			mu.Lock()
			defer mu.Unlock()
			refreshing = false
			if !alive || serial != actionSerial {
				return
			}
			if err != nil {
				message = err.Error()
			} else {
				state, lastSuccess = next, time.Now()
				message = "Connected to FractureOS " + next.Version
				if wantPreview && previewVisible && generation == previewGeneration {
					if previewErr == nil {
						preview = packet
					} else if reqCtx.Err() == nil {
						message = previewErr.Error()
					}
				}
			}
			user32.NewProc("PostMessageW").Call(hwnd, 0x8006, 0, 0)
		}()
	}
	control := func(class, label string, id, x, y, w, h int, style uintptr) uintptr {
		if class == "EDIT" {
			style &^= 0x800000
		}
		v, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(label))), 0x54000000|style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), hwnd, uintptr(id), instance, 0)
		controlFont := normal
		if id >= 100 && id < 100+len(dashboardNav) {
			controlFont = navFont
		}
		user32.NewProc("SendMessageW").Call(v, 0x30, controlFont, 1)
		if class == "EDIT" {
			editChrome[v] = true
			user32.NewProc("SendMessageW").Call(v, 0xd3, 3, 7|7<<16)
			if id == 251 || id == 284 {
				user32.NewProc("SendMessageW").Call(v, 0xc5, notificationListEditLimit, 0)
			}
		}

		children = append(children, v)
		fields[id] = v
		childBounds[v] = dashboardBounds{x: x, y: y, width: w, height: h}
		return v
	}
	editorY := func(y int) (int, bool) {
		if pageIndex == 1 && !wallpaperView {
			return appearanceBounds(y, editorScroll)
		}
		return y, true
	}
	layoutChildren := func(clientWidth int) {
		sidebar := dashboardSidebar(clientWidth)
		for i, v := range children {
			bounds := childBounds[v]
			offsetY := scrollY
			switch {
			case i < len(dashboardNav):
				show := menuOpen || sidebar != 0
				user32.NewProc("ShowWindow").Call(v, uintptr(5*boolNumber(show)))
				if !show {
					continue
				}
				if menuOpen {
					bounds = dashboardMenuBounds(i, clientWidth)
				} else {
					bounds = dashboardTabBounds(i, clientWidth)
				}
			case v == fields[dashboardBackID]:
				user32.NewProc("ShowWindow").Call(v, uintptr(5*boolNumber(sidebar == 0)))
				offsetY = 0
			default:
				if pageIndex == dashboardDeveloperPage && v == fields[3002] {
					user32.NewProc("ShowWindow").Call(v, uintptr(5*boolNumber(sidebar != 0)))
				}
				if pageIndex == 1 && !wallpaperView && editorFields[v] {
					y, visible := editorY(bounds.y)
					bounds.y = y
					user32.NewProc("ShowWindow").Call(v, uintptr(5*boolNumber(visible)))
					if !visible {
						continue
					}
				}
				bounds = dashboardControlBounds(bounds.x, bounds.y, bounds.width, bounds.height, dashboardWorkspaceWidth(clientWidth))
				bounds.x += sidebar
			}
			// Keep the back button in reach while the detail page scrolls.
			// Clip native children whose top moves behind that fixed header.
			clip := 0
			if i > len(dashboardNav) && sidebar == 0 {
				clip = min(bounds.height, max(0, dashboardHeaderHeight-bounds.y+offsetY))
			}
			if clip != clippedTop[v] || clip > 0 {
				var region uintptr
				if clip > 0 {
					region, _, _ = gdi32.NewProc("CreateRectRgn").Call(0, uintptr(clip), uintptr(bounds.width), uintptr(bounds.height))
				}
				ok, _, _ := user32.NewProc("SetWindowRgn").Call(v, region, 0)
				if ok == 0 && region != 0 {
					gdi32.NewProc("DeleteObject").Call(region)
				}
				clippedTop[v] = clip
			}
			user32.NewProc("MoveWindow").Call(v, uintptr(bounds.x), uintptr(bounds.y-offsetY), uintptr(bounds.width), uintptr(bounds.height), 0)
		}
		// MoveWindow defers painting while sibling positions and clipping regions
		// change. Queue one paint for the finished layout, including child
		// borders. The dashboard's own paint excludes child windows.
		const redrawLayout = 0x0001 | 0x0004 | 0x0080 | 0x0400 // INVALIDATE | ERASE | ALLCHILDREN | FRAME
		user32.NewProc("RedrawWindow").Call(hwnd, 0, 0, redrawLayout)
	}
	scrollEditor := func(next int) {
		editorScroll = max(0, min(next, appearanceRows-appearanceVisibleRows))
		more := "More options"
		if editorScroll > 0 {
			more = "Back to top"
		}
		user32.NewProc("SetWindowTextW").Call(fields[2209], uintptr(unsafe.Pointer(wide(more))))
		user32.NewProc("SetScrollPos").Call(fields[2208], 2, uintptr(editorScroll), 1)
		var client winRect
		user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client)))
		layoutChildren(int(client.Right))
	}
	labelWide := func(s string, x, y, w int) {
		captions = append(captions, dashboardCaption{s, x, y, w})
	}
	label := func(s string, x, y int) { labelWide(s, x, y, dashboardLayoutBaseWidth-x-42) }
	edit := func(id int, value string, x, y, w int, password bool) {
		style := uintptr(0x10000 | 0x800000 | 0x80)
		if password {
			style |= 0x20
		}
		control("EDIT", value, id, x, y, w, 30, style)
	}
	button := func(id int, s string, x, y, w int) { control("BUTTON", s, id, x, y, w, 34, 0x10000|0xb) }
	setToggle := func(id int, toggle dashboardToggle) {
		toggles[id] = toggle
		state := "off"
		if toggle.on {
			state = "on"
		}
		user32.NewProc("SetWindowTextW").Call(fields[id], uintptr(unsafe.Pointer(wide(toggle.label+" ("+state+")"))))
		user32.NewProc("InvalidateRect").Call(fields[id], 0, 0)
	}
	check := func(id int, s string, on bool, x, y, w int) {
		control("BUTTON", s, id, x, y, w, 26, 0x10000|0xb)
		setToggle(id, dashboardToggle{label: s, on: on})
	}
	combo := func(id int, values []string, current string, x, y, w int) {
		v := control("COMBOBOX", "", id, x, y, w, 260, 0x10000|0x200000|0x210|3)
		sel := 0
		for i, s := range values {
			user32.NewProc("SendMessageW").Call(v, 0x143, 0, uintptr(unsafe.Pointer(wide(s))))
			if s == current {
				sel = i
			}
		}
		user32.NewProc("SendMessageW").Call(v, 0x14e, uintptr(sel), 0)
	}
	get := func(id int) string {
		v := fields[id]
		size, _, _ := user32.NewProc("GetWindowTextLengthW").Call(v)
		limit := uintptr(4096)
		if id == 251 || id == 284 {
			limit = notificationListEditLimit
		}
		size = min(size, limit)
		buf := make([]uint16, size+1)
		user32.NewProc("GetWindowTextW").Call(v, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		return syscall.UTF16ToString(buf)
	}
	checked := func(id int) bool { return toggles[id].on }
	updateClockSample := func(changed int) {
		if pageIndex != 1 || wallpaperView {
			return
		}
		if minimized, _, _ := user32.NewProc("IsIconic").Call(hwnd); minimized != 0 {
			return
		}
		mu.Lock()
		offset := state.Offset
		mu.Unlock()
		hourOnly := -1
		switch get(2204) {
		case "Show only the hour at :00":
			hourOnly = 1
		case "Show hour and minutes at :00":
			hourOnly = 0
		}
		format := 0
		switch get(2207) {
		case "12 hour (AM/PM)":
			format = 12
		case "24 hour":
			format = 24
		}
		appearance, _, _ := user32.NewProc("SendMessageW").Call(fields[222], 0x147, 0, 0)
		choice := clockSample{face: get(220), theme: get(221), appearance: int(appearance), offset: offset, format: format, hourAtZero: hourOnly}
		switch changed {
		case 221, 222:
			settingsSample = true
		case 220, 2204, 2207:
			settingsSample = false
		}
		packet, err := nativeClockSample(choice)
		previewHint = "Clock face and time format"
		if settingsSample {
			previewHint = "Selected menu colours"
			packet.Model = strings.Replace(packet.Model, "\nEND\n", "\npreview_settings=1\nEND\n", 1)
		} else if changed == 2204 || hourOnly >= 0 {
			packet.Model = onTheHourModel(packet.Model, packet.Received, offset)
			previewHint = "How the clock looks on the hour"
		}
		// The preview buttons draw their selection from settingsSample.
		for _, id := range []int{2213, 2214} {
			if button := fields[id]; button != 0 {
				user32.NewProc("InvalidateRect").Call(button, 0, 0)
			}
		}
		clockPreview, clockPreviewError = packet, ""
		if err != nil {
			clockPreviewError = err.Error()
		}
		invalidate()
	}
	stopGalleryWork := func() {
		if galleryCancel != nil {
			galleryCancel()
			galleryCancel = nil
		}
		galleryGeneration++
		mu.Lock()
		galleryResult = nil
		mu.Unlock()
	}
	releaseGallery := func() {
		stopGalleryWork()
		gallery = nativeWallpaperCatalog{}
		galleryFrame, galleryNote = nil, ""
	}
	loadGallery := func(loadCatalog bool) {
		stopGalleryWork()
		galleryFrame, galleryNote = nil, "Loading preview…"
		clockPreview = homePreviewPacket{}
		if loadCatalog {
			user32.NewProc("EnableWindow").Call(fields[2202], 0)
		}
		ctx, done := context.WithCancel(windowCtx)
		galleryCancel = done
		result := dashboardGalleryResult{gallery: gallery, generation: galleryGeneration, loaded: loadCatalog}
		conf := c
		go func() {
			if loadCatalog {
				list, err := readNativeWallpaperCatalog(ctx, conf)
				if err != nil {
					result.problem = err.Error()
				} else {
					result.gallery = list
				}
			}
			if len(result.gallery.options) != 0 && ctx.Err() == nil {
				frame, err := nativeWallpaperFrame(ctx, result.gallery.options[result.gallery.selected])
				if err != nil {
					result.problem = err.Error()
				}
				result.frame = frame
			}
			mu.Lock()
			ready := alive && ctx.Err() == nil
			if ready {
				galleryResult = &result
			}
			mu.Unlock()
			if ready {
				user32.NewProc("PostMessageW").Call(hwnd, wmWallpaperPreview, 0, 0)
			}
		}()
		invalidate()
	}
	selectWallpaper := func(index int) {
		if len(gallery.options) == 0 {
			return
		}
		gallery.selected = (index + len(gallery.options)) % len(gallery.options)
		user32.NewProc("SendMessageW").Call(fields[2201], 0x14e, uintptr(gallery.selected), 0)
		loadGallery(false)
	}
	noticeControls := func() {
		groups := [][]int{{3310, 3311, 280}, {281, 282, 283}, {252, 254, 286}, {255, 256, 257}}
		show := func(id int, visible bool) {
			if fields[id] != 0 {
				command := uintptr(0)
				if visible {
					command = 5
				}
				user32.NewProc("ShowWindow").Call(fields[id], command)
			}
		}
		for section, ids := range groups {
			for _, id := range ids {
				show(id, section == noticeSection && noticeEditor == 0)
			}
		}
		show(284, noticeSection == 0 && noticeEditor == 284)
		show(251, noticeSection == 0 && noticeEditor == 251)
		show(3312, noticeSection == 0 && noticeEditor != 0)
		for _, id := range []int{282, 283} {
			user32.NewProc("EnableWindow").Call(fields[id], uintptr(boolNumber(checked(281))))
		}
		invalidate()
	}
	deviceQuietControls := func() {
		enabled := checked(3330)
		for _, id := range []int{3331, 3332, 3333} {
			user32.NewProc("EnableWindow").Call(fields[id], uintptr(boolNumber(enabled)))
		}
		user32.NewProc("EnableWindow").Call(fields[3334], uintptr(boolNumber(enabled && get(3331) == "Switch to Bedside")))
	}
	isAddonPage := func() bool {
		return pageIndex == dashboardAddonsPage || pageIndex == dashboardInstalledAddonsPage || pageIndex == dashboardAddonSettingsPage
	}
	sectionTabs := func() {
		type tab struct {
			label string
			page  int
		}
		var tabs []tab
		tabWidth := 152
		switch dashboardNav[dashboardNavIndex(pageIndex)].page {
		case dashboardDevicePage:
			tabs = []tab{{"General", dashboardDevicePage}, {"Quiet hours", dashboardQuietPage}, {"Timers & alarm", dashboardTimersPage}}
		case 1:
			tabWidth = 190
			tabs = []tab{{"Clock & colours", 1}, {"Wallpaper", 25}}
		case dashboardAppsPage:
			if isAddonPage() {
				tabs = []tab{{"Browse add-ons", dashboardAddonsPage}, {"Installed add-ons", dashboardInstalledAddonsPage}, {"App settings", dashboardAddonSettingsPage}}
				button(4530, "← Apps", 523, 86, 142)
			} else if pageIndex == dashboardAppsPage || pageIndex == dashboardEnabledPage {
				tabs = []tab{{"All apps", dashboardAppsPage}, {"Enabled", dashboardEnabledPage}}
				button(4530, "Browse add-ons…", 357, 86, 207)
			} else {
				tabs = []tab{{"‹ Back to apps", cataloguePage}}
			}
		case dashboardScreenPage:
			tabs = []tab{{"Screen", dashboardScreenPage}, {"Audio", dashboardAudioPage}, {"Browser pairing", dashboardExtensionPage}}
		case 5:
			tabs = []tab{{"Software updates", 5}, {"What's new", dashboardNewsPage}}
		}
		for i, tab := range tabs {
			button(3000+tab.page, tab.label, 25+i*(tabWidth+14), 86, tabWidth)
		}
	}
	sourceIndex := func(id int) int {
		index, _, _ := user32.NewProc("SendMessageW").Call(fields[id], 0x147, 0, 0)
		return int(index)
	}
	var screenModes []int
	screenMode := func() int {
		index := sourceIndex(4030)
		if index >= 0 && index < len(screenModes) {
			return screenModes[index]
		}
		return 0
	}
	loadScreenSources := func() {
		mode := screenMode()
		if mode == 3 {
			screenSources = nil
			if displayDriverPresent() {
				screenSources = []windowsMirrorSource{{title: "TomTom ONE v6", extended: true}}
			}
		} else {
			screenSources = windowsMirrorSources(mode == 1)
			if mode == 4 {
				screenSources = secondaryDisplaySources(screenSources)
			}
		}
		invalidate()
		list := fields[4031]
		user32.NewProc("SendMessageW").Call(list, 0x14b, 0, 0)
		for _, source := range screenSources {
			user32.NewProc("SendMessageW").Call(list, 0x143, 0, uintptr(unsafe.Pointer(wide(source.title))))
		}
		if len(screenSources) == 0 {
			missing := "No sources available"
			if mode == 3 {
				missing = "Display driver required"
			} else if mode == 4 {
				missing = "No second display found"
			}
			user32.NewProc("SendMessageW").Call(list, 0x143, 0, uintptr(unsafe.Pointer(wide(missing))))
		}
		user32.NewProc("SendMessageW").Call(list, 0x14e, 0, 0)
		user32.NewProc("ShowWindow").Call(fields[4037], uintptr(5*boolNumber(mode == 3 || mode == 4)))
		user32.NewProc("ShowWindow").Call(fields[4038], uintptr(5*boolNumber(mode == 4)))
		for _, id := range []int{4040, 4041, 4042, 4043} {
			user32.NewProc("ShowWindow").Call(fields[id], uintptr(5*boolNumber(mode == 2)))
		}
	}
	var lastForwardingState windowsForwardingState
	updateForwardingButtons := func() {
		state := forwarding.snapshot()
		lastForwardingState = state
		user32.NewProc("EnableWindow").Call(fields[4034], uintptr(boolNumber(!state.running && len(screenSources) > 0)))
		user32.NewProc("EnableWindow").Call(fields[4035], uintptr(boolNumber(state.running)))
		user32.NewProc("EnableWindow").Call(fields[4036], uintptr(boolNumber(state.folder != "")))
	}
	selectedOutput := func() string {
		if i := sourceIndex(4052); i >= 0 && i < len(audioOutputs) {
			return audioOutputs[i].ID
		}
		return c.WindowsAudioEndpoint
	}
	updateAudioControls := func() {
		for _, id := range []int{4052, 4057} {
			user32.NewProc("EnableWindow").Call(fields[id], uintptr(boolNumber(sourceIndex(4051) == 0)))
		}
	}
	loadAudioOutputs := func(endpoint string) {
		devices, err := audioDevices()
		if err != nil {
			mu.Lock()
			message = "Couldn’t list Windows outputs. Check Sound settings and refresh."
			mu.Unlock()
			invalidate()
		}
		var selected int
		audioOutputs, selected = playbackChoices(devices, endpoint)
		list := fields[4052]
		user32.NewProc("SendMessageW").Call(list, 0x14b, 0, 0)
		for _, output := range audioOutputs {
			user32.NewProc("SendMessageW").Call(list, 0x143, 0, uintptr(unsafe.Pointer(wide(output.Name))))
		}
		user32.NewProc("SendMessageW").Call(list, 0x14e, uintptr(selected), 0)
	}
	showField := func(id int, on bool) {
		if field := fields[id]; field != 0 {
			user32.NewProc("ShowWindow").Call(field, uintptr(5*boolNumber(on)))
		}
	}
	connectionBasics := func() (mode, saveY int, pairing, trial bool) {
		mode = sourceIndex(290)
		pairing = mode == 1 && (pairingDetails || c.DeveloperMode)
		trial = mode == 2 && c.DeveloperMode
		saveY = 297
		switch {
		case c.DeveloperMode:
			saveY = 457
		case pairing:
			saveY = 411
		case mode == 1:
			saveY = 339
		}
		return
	}
	pageHeight := func() int {
		if menuOpen {
			return dashboardMenuHeight
		}
		connectionHeight := 0
		if pageIndex == 2 {
			_, saveY, _, _ := connectionBasics()
			connectionHeight = saveY + 109
		}
		return dashboardPageHeight(pageIndex, c.DeveloperMode, wallpaperView, connectionHeight)
	}
	updateDetails := func() {
		mode, saveY, pairing, trial := connectionBasics()
		showField(291, mode == 0 && c.DeveloperMode)
		showField(230, mode == 1)
		showField(293, mode == 1)
		showField(294, mode == 1 && !c.DeveloperMode)
		showField(231, pairing)
		showField(232, pairing)
		showField(4070, trial)
		showField(4071, trial)
		showField(4072, trial && effectiveConnectionMode(c) == "direct")
		caption := "Pair or edit hub"
		if pairingDetails {
			caption = "Hide pairing details"
		}
		user32.NewProc("SetWindowTextW").Call(fields[294], uintptr(unsafe.Pointer(wide(caption))))
		for _, id := range []int{235, 3018} {
			field := fields[id]
			box := childBounds[field]
			box.y = saveY
			childBounds[field] = box
		}
	}
	// Detail pages use the entire width on the virtual monitor and scroll vertically.
	type scrollInfo struct {
		size, mask uint32
		min, max   int32
		page       uint32
		pos, track int32
	}
	var layingOutViewport bool
	syncViewport := func() {
		if layingOutViewport {
			return
		}
		layingOutViewport = true
		defer func() { layingOutViewport = false }()
		var client winRect
		user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client)))
		height := pageHeight()
		if sidebar := dashboardSidebar(int(client.Right)); !menuOpen && sidebar != 0 {
			height = max(height, 581)
		}
		for pass := 0; pass < 2; pass++ {
			view := int(client.Bottom)
			scrollY = max(0, min(scrollY, height-view))
			info := scrollInfo{size: uint32(unsafe.Sizeof(scrollInfo{})), mask: 7, max: int32(max(view, height) - 1), page: uint32(max(1, view)), pos: int32(scrollY)}
			user32.NewProc("SetScrollInfo").Call(hwnd, 1, uintptr(unsafe.Pointer(&info)), 1)
			user32.NewProc("ShowScrollBar").Call(hwnd, 0, 0)
			user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client)))
		}
		layoutChildren(int(client.Right))
	}
	scrollViewport := func(request uintptr) {
		position := &scrollY
		info := scrollInfo{size: uint32(unsafe.Sizeof(scrollInfo{})), mask: 0x17}
		user32.NewProc("GetScrollInfo").Call(hwnd, 1, uintptr(unsafe.Pointer(&info)))
		switch request {
		case 0:
			*position -= 42
		case 1:
			*position += 42
		case 2:
			*position -= int(info.page)
		case 3:
			*position += int(info.page)
		case 4, 5:
			*position = int(info.track)
		case 6:
			*position = 0
		case 7:
			*position = int(info.max)
		default:
			return
		}
		syncViewport()
	}
	var buildPage func()
	buildPage = func() {
		if pageKey := pageIndex*2 + boolNumber(wallpaperView); pageKey != laidOutPage {
			laidOutPage = pageKey
			scrollY = 0
		}
		editorScroll, wheelDelta = 0, 0
		settingsSample = false
		profileChanged = false
		if latest, err := readConfig(); err == nil {
			c = latest
		}
		pairingDetails = effectiveConnectionMode(c) == "hub" && (c.Token == "" || c.Fingerprint == "")
		setHomePreviewVisible(pageIndex == 0 && !menuOpen && !forwarding.snapshot().running)
		if pageIndex != 0 || menuOpen {
			renderer.close()
		}
		clockPreview = homePreviewPacket{}
		releaseGallery()

		for _, v := range children {
			user32.NewProc("DestroyWindow").Call(v)
		}
		children = nil
		clippedTop = map[uintptr]int{}
		childBounds = map[uintptr]dashboardBounds{}
		editChrome = map[uintptr]bool{}
		editorFields = map[uintptr]bool{}
		captions = captions[:0]
		fields = map[int]uintptr{}
		toggles = map[int]dashboardToggle{}
		for i, s := range dashboardNav {
			bounds := dashboardTabBounds(i, 0)
			button(100+i, s.title, bounds.x, bounds.y, bounds.width)
		}
		if menuOpen {
			waitingForApps, sampleOnly = false, false
			syncViewport()
			return
		}
		backLabel := "← All sections"
		switch pageIndex {
		case dashboardDeveloperPage:
			backLabel = "← Connection"
		case 3, dashboardAgendaPage, dashboardMediaPage, dashboardSensorsPage, dashboardAddonsPage, dashboardInstalledAddonsPage, dashboardAddonSettingsPage:
			backLabel = "← Apps"
		}
		button(dashboardBackID, backLabel, 12, 10, 137)
		mu.Lock()
		st := state
		q := integrations
		loaded := appsLoaded
		displayedAppsRevision = appsRevision
		waitingForApps = !loaded && (pageIndex == 3 || pageIndex == dashboardAgendaPage || pageIndex == dashboardAudioPage || pageIndex == dashboardMediaPage)
		sampleOnly = lastSuccess.IsZero() && (pageIndex == dashboardDevicePage || (pageIndex == 1 && !wallpaperView))
		mu.Unlock()
		sectionTabs()
		if waitingForApps {
			button(4503, "Reconnect", 737, 86, 143)
		}
		switch pageIndex {
		case 0:
			button(3001, "Personalise clock", 42, 440, 182)
			button(3002, "Connection", 236, 440, 186)
			button(213, "Refresh", 42, 488, 182)
			button(3006, "Device settings", 236, 488, 186)
			button(3014, "Forwarding", 481, 202, 379)
			button(3004, "Notifications", 481, 254, 180)
			button(3003, "Weather", 675, 254, 185)

			edit(210, "25", 482, 486, 86, false)
			button(211, "Start timer", 580, 484, 134)
			button(212, "Cancel", 726, 484, 134)
			if c.DeveloperMode {
				button(216, "Connection details", 42, 571, 205)
			}
			clockPreview, clockPreviewError = deviceClockSample(st)

		case 1:
			if wallpaperView {
				label("Wallpaper", 42, 150)
				combo(2201, []string{"Loading wallpapers…"}, "", 42, 185, 402)
				button(2211, "‹ Previous", 42, 235, 138)
				button(2212, "Next ›", 190, 235, 138)
				button(2202, "Apply wallpaper", 42, 300, 210)
				button(2203, "Upload or crop…", 42, 354, 210)
				user32.NewProc("EnableWindow").Call(fields[2202], 0)
				break
			}
			labelWide("Clock face", 48, 147, 375)
			button(2220, "‹", 48, 178, 42)
			combo(220, dashboardFaces, st.Face, 100, 181, 298)
			button(2221, "›", 408, 178, 42)
			labelWide("Menu colour", 48, 233, 375)
			button(2222, "‹", 48, 264, 42)
			combo(221, dashboardThemes, st.Theme, 100, 267, 298)
			button(2223, "›", 408, 264, 42)
			labelWide("Day and night", 48, 319, 375)
			appearance := []string{"Night", "Day", "Automatic (day from 07:00 to 19:00)"}
			a := max(0, min(st.Appearance, 2))
			combo(222, appearance, appearance[a], 48, 350, 402)
			labelWide("Time format", 48, 405, 375)
			formats := []string{"Face default", "12 hour (AM/PM)", "24 hour"}
			format := formats[0]
			if st.ClockFormat != nil {
				if *st.ClockFormat == 12 {
					format = formats[1]
				} else if *st.ClockFormat == 24 {
					format = formats[2]
				}
			}
			combo(2207, formats, format, 48, 436, 402)
			if st.ClockFormat == nil {
				user32.NewProc("EnableWindow").Call(fields[2207], 0)
			}
			labelWide("On the hour", 48, 491, 375)
			combo(2204, []string{"Keep hour display", "Show only the hour at :00", "Show hour and minutes at :00"}, "", 48, 522, 402)
			for _, id := range []int{2220, 220, 2221, 2222, 221, 2223, 222, 2207, 2204} {
				editorFields[fields[id]] = true
			}
			bar := control("SCROLLBAR", "", 2208, 468, 147, 17, 326, 0x10001)
			user32.NewProc("SetScrollRange").Call(bar, 2, 0, appearanceRows-appearanceVisibleRows, 1)
			button(2209, "More options", 48, 506, 179)
			if c.DeveloperMode {
				button(2205, "Edit widgets…", 244, 506, 206)
			}
			button(227, "Apply to TomTom", 48, 577, 213)
			button(2210, "Reset changes", 277, 577, 178)
			button(2213, "Clock", 532, 504, 151)
			button(2214, "Menu", 699, 504, 158)
		case 2:
			modeLabel := "Windows or Linux hub"
			if effectiveConnectionMode(c) == "direct" {
				modeLabel = "Direct USB to this PC"
			}
			label("How is your TomTom connected?", 48, 150)
			modes := []string{"Direct USB to this PC", "Windows or Linux hub"}
			if releaseChannel == "developer" && (c.DeveloperMode || experimentalWinUSB(c)) {
				rawLabel := "WinUSB (experimental)"
				if !c.DeveloperMode {
					rawLabel = "WinUSB (configured)"
				}
				modes = append(modes, rawLabel)
				if experimentalWinUSB(c) {
					modeLabel = rawLabel
				}
			}
			combo(290, modes, modeLabel, 48, 183, 355)
			if releaseChannel == "developer" && c.DeveloperMode {
				vendor, product := "", ""
				if c.RawUSBVendor != 0 {
					vendor = fmt.Sprintf("0x%04x", c.RawUSBVendor)
				}
				if c.RawUSBProduct != 0 {
					product = fmt.Sprintf("0x%04x", c.RawUSBProduct)
				}
				edit(4070, vendor, 48, 283, 165, false)
				edit(4071, product, 240, 283, 165, false)
				button(4072, "Prepare USB trial…", 435, 280, 236)
			}
			if c.DeveloperMode {
				edit(291, c.Device, 48, 303, 307, false)
				check(292, "Show CPU and memory use in Desk mode", c.HubMetrics, 48, 400, 600)
			}
			edit(230, c.Hub, 48, 265, 504, false)
			button(293, "Find paired hub", 572, 263, 265)
			edit(231, c.Fingerprint, 48, 367, 384, false)
			edit(232, "", 456, 367, 382, true)
			button(294, "Pair or edit hub", 420, 183, 250)
			button(235, "Save connection", 48, 297, 222)
			button(3018, "Developer settings…", 288, 297, 290)
			updateDetails()
		case dashboardDeveloperPage:
			button(3002, "← Connection", 25, 86, 176)
			check(4080, "Developer mode", c.DeveloperMode, 48, 155, 385)
			labelWide("Show technical and experimental options in the dashboard.", 48, 199, 790)
			if c.DeveloperMode {
				labelWide("Connection diagnostics, weather coordinates, screen recording and other tools.", 48, 231, 800)
				button(214, "Open web dashboard", 48, 290, 255)
			}
		case dashboardAppsPage, dashboardEnabledPage:
			cataloguePage = pageIndex
			list := appCatalogue(c, q, loaded, pageIndex == dashboardEnabledPage)
			if appStart >= len(list) {
				appStart = 0
			}
			visibleApps = list[appStart:min(appStart+4, len(list))]
			for i, app := range visibleApps {
				tile := appTile(i, c.DeveloperMode)
				actionY := 72
				if c.DeveloperMode {
					actionY = 146
				}
				button(3000+app.page, "Open  ›", tile.x+tile.width-158, tile.y+actionY, 133)
			}
			if appStart > 0 {
				button(4501, "Previous", 25, 590, 143)
			}
			if appStart+4 < len(list) {
				button(4502, "Next", 183, 590, 143)
			}
			button(4503, "Refresh", 737, 86, 143)
		case dashboardAddonsPage, dashboardInstalledAddonsPage, dashboardAddonSettingsPage:
			if addonPreview {
				addonState, addonProblem = demoAddons, ""
			} else {
				library, err := loadAddons(configDir())
				addonState, addonProblem = library, ""
				if err != nil {
					addonProblem = err.Error()
				}
			}
			previewLabel := "Try preview"
			if addonPreview {
				previewLabel = "Exit preview"
			}
			button(4531, previewLabel, 684, 86, 190)
			if addonProblem != "" {
				button(4532, "Reload library", 42, 184, 240)
				break
			}
			if pageIndex == dashboardAddonsPage {
				button(4533, "Import add-on…", 42, 146, 245)
				button(4534, "Save example…", 300, 146, 213)
				for i, pkg := range bundledAddons {
					action := "Install"
					if _, ok := addonState[pkg.ID]; ok {
						action = "Open"
					}
					button(4540+i, action, 57, 287+i*140, 174)
				}
				break
			}
			items := sortedAddons(addonState)
			if len(items) == 0 {
				button(4539, "Browse add-ons", 42, 207, 225)
				break
			}
			names := make([]string, 0, len(items))
			selectedIndex := 0
			for i, item := range items {
				name := item.Package.Name
				if !item.Enabled {
					name += " (disabled)"
				}
				if item.Package.ID == addonSelected {
					selectedIndex = i
				}
				names = append(names, name+" · "+item.Package.ID)
			}
			item := items[selectedIndex]
			addonSelected = item.Package.ID
			combo(4535, names, names[selectedIndex], 42, 143, 820)
			if pageIndex == dashboardInstalledAddonsPage {
				button(4536, "Open settings", 53, 294, 225)
				toggleLabel := "Enable"
				if item.Enabled {
					toggleLabel = "Disable"
				}
				button(4537, toggleLabel, 291, 294, 195)
				button(4538, "Uninstall…", 499, 294, 195)
				break
			}
			if item.Package.Kind == addonTimer {
				labelWide("Focus minutes", 53, 287, 300)
				labelWide("Break minutes", 402, 287, 300)
				edit(4542, strconv.Itoa(item.Package.Focus), 53, 315, 172, false)
				edit(4543, strconv.Itoa(item.Package.Break), 402, 315, 172, false)
				button(4544, "Save durations", 53, 362, 225)
				button(4545, "Start focus", 53, 427, 218)
				button(4546, "Start break", 281, 427, 218)
				button(4547, "Cancel countdown", 509, 427, 311)
				user32.NewProc("EnableWindow").Call(fields[4545], uintptr(boolNumber(item.Enabled)))
				user32.NewProc("EnableWindow").Call(fields[4546], uintptr(boolNumber(item.Enabled)))
			} else {
				button(4548, "Apply palette", 53, 303, 223)
				user32.NewProc("EnableWindow").Call(fields[4548], uintptr(boolNumber(item.Enabled)))
				if item.PreviousTheme != "" {
					button(4549, "Restore previous colours", 53, 359, 300)
				}
				if !addonPreview {
					button(3001, "Choose another palette", 300, 303, 341)
				}
			}
		case dashboardMediaPage:
			check(233, "Share Spotify from this PC", c.MediaEnabled, 48, 216, 370)
			check(234, "Show the track on the clock", c.MediaStatus, 48, 277, 370)
			check(262, "Look up lyrics on request", q.LyricsEnabled == nil || *q.LyricsEnabled, 48, 338, 370)
			if !loaded {
				user32.NewProc("EnableWindow").Call(fields[262], 0)
			}
			button(3315, "Save music", 48, 464, 223)
			button(3011, "Open audio settings", 488, 395, 250)
		case dashboardSensorsPage:
			check(236, "Show CPU temperature", c.WindowsTemperature, 48, 218, 360)
			button(239, "Check sensor", 48, 303, 205)
			button(3316, "Save settings", 48, 463, 210)
			if c.DeveloperMode {
				button(237, "Get sensor modules", 488, 218, 345)
				button(238, "Install PawnIO…", 488, 271, 345)
				button(261, "Authorise sensor…", 488, 324, 345)
			} else {
				button(3018, "Developer settings…", 488, 248, 300)
				childBounds[fields[3316]] = dashboardBounds{48, 347, 210, 34}
			}
		case 3:
			check(240, "Get local weather", q.Weather.Enabled, 48, 152, 365)
			labelWide("Find your city or town", 48, 202, 365)
			edit(248, "", 48, 235, 246, false)
			button(249, "Search", 309, 233, 111)
			displayedPlaces = nil
			combo(2480, []string{"Choose a matching place"}, "", 48, 288, 372)
			labelWide("Show weather on the TomTom", 477, 202, 380)
			mode := []string{"Off", "Unusual conditions only", "Always"}
			a := st.Weather
			if a < 0 || a > 2 {
				a = 1
			}
			combo(246, mode, mode[a], 477, 235, 374)
			for i, value := range []float64{q.Weather.Latitude, q.Weather.Longitude, q.Weather.Hot, q.Weather.Cold, q.Weather.Wind} {
				edit(241+i, fmt.Sprint(value), 48+163*i, 383, 142, false)
				showField(241+i, c.DeveloperMode)
			}
			saveY := 349
			if c.DeveloperMode {
				saveY = 457
				labelWide("Open-Meteo and GeoNames · CC BY 4.0 · For information only", 48, 516, 800)
			} else {
				labelWide("Open-Meteo and GeoNames · CC BY 4.0", 48, 395, 800)
			}
			button(247, "Save weather", 48, saveY, 207)
			if !loaded {
				user32.NewProc("EnableWindow").Call(fields[247], 0)
			}
		case 4:
			quietStart, quietEnd := q.Notifications.QuietStart, q.Notifications.QuietEnd
			if quietStart == "" {
				quietStart = "22:00"
			}
			if quietEnd == "" {
				quietEnd = "07:00"
			}
			label("Forwarding", 42, 142)
			check(250, "Allow forwarding through the hub", q.Notifications.Enabled, 42, 181, 374)
			check(285, "Play a chime on the TomTom", q.Notifications.SoundEnabled, 42, 223, 374)
			button(3320, "App filters", 42, 276, 374)
			button(3321, "Quiet hours · Windows PC", 42, 320, 374)
			button(3322, "TomTom display", 42, 364, 374)
			button(3323, "Windows access", 42, 408, 374)
			button(253, "Save notifications", 42, 466, 185)
			button(258, "Send test", 238, 466, 178)
			check(280, "Only forward allow-listed apps", q.Notifications.AllowListOnly, 483, 181, 366)
			button(3310, "Edit", 774, 227, 78)
			button(3311, "Edit", 774, 308, 78)
			const filterEditStyle = 0x10000 | 0x200000 | 4 | 0x40 | 0x1000
			control("EDIT", strings.Join(q.Notifications.Allowed, "\r\n"), 284, 483, 208, 368, 162, filterEditStyle)
			control("EDIT", strings.Join(q.Notifications.Excluded, "\r\n"), 251, 483, 208, 368, 162, filterEditStyle)
			button(3312, "Done", 483, 386, 130)
			check(281, "Schedule quiet hours", q.Notifications.QuietHoursEnabled, 483, 181, 366)
			edit(282, quietStart, 483, 246, 154, false)
			edit(283, quietEnd, 657, 246, 154, false)
			check(252, "Show notifications on the TomTom", st.Notifications != 0, 483, 181, 366)
			duration := st.NoticeSeconds
			if duration < 1 {
				duration = 10
			}
			edit(254, strconv.Itoa(duration), 483, 249, 140, false)
			if st.Muted != nil {
				check(286, "Mute notifications now", *st.Muted != 0, 483, 303, 366)
			}
			check(255, "Forward new Windows notifications", c.WindowsNotifications, 483, 181, 366)
			button(256, "Grant access", 483, 239, 166)
			button(257, "Windows settings", 660, 239, 192)
			noticeControls()
		case dashboardDevicePage:
			selectedProfile = st.ConfiguredProfile
			if selectedProfile == "" {
				selectedProfile = st.Profile
			}
			if selectedProfile == "" {
				selectedProfile = "minimal"
			}
			labelWide("Clock mode", 48, 149, 375)
			button(201, "Minimal", 48, 184, 129)
			button(202, "Desk", 185, 184, 114)
			button(203, "Bedside", 307, 184, 128)
			if sampleOnly {
				st.Brightness = 100
			}
			labelWide("Brightness (1–100)", 48, 244, 202)
			edit(223, strconv.Itoa(st.Brightness), 48, 274, 159, false)
			labelWide("UTC offset (min)", 245, 244, 203)
			edit(224, strconv.Itoa(st.Offset), 245, 274, 190, false)
			controlsY := 326
			if c.DeveloperMode {
				labelWide("Menu timeout in seconds (0 = off)", 48, 324, 417)
				edit(228, strconv.Itoa(st.MenuTimeout), 48, 354, 159, false)
				controlsY = 413
			}
			check(225, "Show PC data in Desk mode", st.Telemetry != 0, 48, controlsY, 387)
			check(226, "Enable music controls", st.Media != 0, 48, controlsY+37, 387)
			button(3338, "Save device settings", 48, controlsY+82, 239)
			if st.DynamicBrightness != nil {
				check(4613, "Automatic brightness", *st.DynamicBrightness, 495, controlsY+55, 342)
			}
			clockPreview, clockPreviewError = deviceClockSample(st)
		case dashboardQuietPage:
			label("TomTom quiet hours · device local time", 42, 146)
			behavior := "Mute notifications"
			if max(st.QuietMode, st.QuietAction) == 2 {
				behavior = "Switch to Bedside"
			}
			if st.BedsideBrightness == 0 {
				st.QuietStart, st.QuietEnd, st.BedsideBrightness = 1320, 420, 5
			}
			check(3330, "Schedule quiet hours", st.QuietMode != 0, 42, 189, 352)
			label("During quiet hours", 42, 231)
			combo(3331, []string{"Mute notifications", "Switch to Bedside"}, behavior, 42, 261, 235)
			label("Starts (HH:MM)", 305, 231)
			edit(3332, fmt.Sprintf("%02d:%02d", st.QuietStart/60, st.QuietStart%60), 305, 261, 132, false)
			label("Ends (HH:MM)", 465, 231)
			edit(3333, fmt.Sprintf("%02d:%02d", st.QuietEnd/60, st.QuietEnd%60), 465, 261, 132, false)
			label("Bedside brightness", 630, 231)
			edit(3334, strconv.Itoa(st.BedsideBrightness), 630, 261, 146, false)
			button(3337, "Save quiet hours", 42, 318, 213)
			if st.Muted != nil {
				check(3335, "Mute TomTom notifications now", *st.Muted != 0, 42, 379, 412)
			}
			deviceQuietControls()
		case dashboardTimersPage:
			label("Countdown (minutes)", 42, 146)
			edit(210, "25", 42, 196, 100, false)
			button(211, "Start timer", 162, 193, 170)
			button(212, "Cancel timer", 344, 193, 170)
			button(3318, "Timers and visual alarm…", 42, 263, 250)
		case dashboardAgendaPage:
			agenda := defaultAgenda()
			if q.Agenda != nil {
				agenda = *q.Agenda
			}
			check(4504, "Show upcoming events", agenda.Enabled, 48, 208, 367)
			feedLabel := "Calendar link (HTTPS, ICS)"
			if agenda.FeedURL != "" {
				feedLabel = "New link (blank keeps saved calendar)"
			}
			labelWide(feedLabel, 48, 264, 380)
			edit(4505, "", 48, 298, 366, true)
			check(4506, "Show event locations", agenda.ShowLocation, 48, 360, 367)
			labelWide("Events (1–8)", 488, 211, 162)
			edit(4507, strconv.Itoa(agenda.MaxEvents), 488, 245, 140, false)
			labelWide("Days (1–7)", 670, 211, 161)
			edit(4508, strconv.Itoa(max(1, agenda.Days)), 670, 245, 146, false)
			labelWide("Remind me before events (minutes)", 488, 311, 365)
			edit(4509, strconv.Itoa(agenda.ReminderMinutes), 488, 345, 141, false)
			button(4510, "Save agenda", 48, 466, 199)
			if c.DeveloperMode {
				button(2490, "Open web editor…", 488, 466, 228)
			}
			if !loaded || q.Agenda == nil {
				user32.NewProc("EnableWindow").Call(fields[4510], 0)
			}
		case dashboardScreenPage:
			labelWide("Choose what to share", 48, 150, 410)
			modes := []string{"Entire display", "App window"}
			screenModes = []int{0, 1}
			if c.DeveloperMode {
				modes, screenModes = append(modes, "Display region"), append(screenModes, 2)
			}
			if displayDriverPresent() {
				modes, screenModes = append(modes, "Extend desktop (Fracture adapter)"), append(screenModes, 3)
			}
			modes, screenModes = append(modes, "Existing second display"), append(screenModes, 4)
			combo(4030, modes, "", 48, 190, 370)
			combo(4031, []string{"Loading sources…"}, "", 48, 236, 370)
			user32.NewProc("SendMessageW").Call(fields[4031], 0x160, 490, 0)
			button(4032, "Refresh list", 48, 283, 160)
			button(4037, "Display settings", 220, 283, 197)
			displaySetup := "Get virtual display driver…"
			if driverKitHas(filepath.Join("display", "MttVDD.inf")) {
				displaySetup = "Install Virtual Display Driver…"
			}
			button(4038, displaySetup, 48, 327, 330)
			shareY, closeY := 371, 215
			if c.DeveloperMode {
				shareY, closeY = 410, 330
				for i, v := range []string{"0", "0", "320", "240"} {
					edit(4040+i, v, 48+i*94, 357, 78, false)
				}
				labelWide("Sharing options", 483, 150, 365)
				check(4033, "Record up to 100 MB", false, 483, 195, 370)
				button(4036, "Open recording", 483, 235, 220)
			}
			button(4034, "Start sharing", 48, shareY, 201)
			button(4035, "Stop", 265, shareY, 153)
			labelWide("When I close this window", 483, closeY-38, 365)
			closeLabel := map[string]string{"keep": "Keep sharing", "stop": "Stop sharing"}[c.MirrorCloseAction]
			combo(4044, []string{"Ask each time", "Keep sharing", "Stop sharing"}, closeLabel, 483, closeY, 333)
			// Browser pairing is also a tab. Keep the shortcut in the expanded view.
			if c.DeveloperMode {
				button(4064, "Pair Chrome or Edge…", 483, 412, 270)
			}
			loadScreenSources()
			updateForwardingButtons()
		case dashboardAudioPage:
			audio := defaultAudioConfig()
			if q.Audio != nil {
				audio = *q.Audio
			}
			check(4050, "Play sound on the TomTom", audio.Enabled, 48, 151, 372)
			shift := 0
			if !c.DeveloperMode {
				shift = 45
			}
			labelWide("Where is the sound playing?", 48, 204, 375)
			source := map[string]string{"windows": "Windows PC", "linux": "Linux hub"}[audio.Source]
			combo(4051, []string{"Windows PC", "Linux hub"}, source, 48, 235, 365)
			labelWide("Windows playback device", 48, 285-shift/2, 375)
			combo(4052, []string{"Windows default output"}, "", 48, 316-shift/2, 365)
			user32.NewProc("SendMessageW").Call(fields[4052], 0x160, 460, 0)
			button(4057, "Refresh outputs", 199, 399-shift, 214)
			loadAudioOutputs(c.WindowsAudioEndpoint)
			updateAudioControls()
			labelWide("TomTom volume (1–100)", 48, 368-shift, 375)
			edit(4053, strconv.Itoa(audio.Volume), 48, 401-shift, 110, false)
			button(4054, "Save audio", 48, 472-shift, 191)
			button(4055, "Windows volume mixer", 484, 281, 260)
			audioSetup := "Get a virtual cable…"
			if driverKitHas("VBCABLE_Driver_Pack46.zip") {
				audioSetup = "Install VB-CABLE…"
			}
			button(4056, audioSetup, 484, 438-shift, 260)
		case dashboardExtensionPage:
			label("Chrome and Edge extension", 42, 146)
			extensionStatus := "Starting the local extension connection…"
			if ready, hostErr := chromeExtensionServerState(); hostErr != "" {
				extensionStatus = "Unavailable: " + noticeText(hostErr, 72)
			} else if ready && chromeExtensionPaired() {
				extensionStatus = "Windows app ready · extension paired"
			} else if ready {
				extensionStatus = "Windows app ready · pair the extension once"
			}
			control("STATIC", extensionStatus, 4060, 42, 180, 650, 26, 0x10000)
			label("One-time pairing code · expires after 5 minutes", 42, 220)
			edit(4061, "", 42, 252, 204, false)
			user32.NewProc("SendMessageW").Call(fields[4061], 0xcf, 1, 0)
			button(4062, "Generate code", 258, 250, 170)
			button(4063, "Revoke pairing", 42, 300, 170)
			labelWide("Enter the code in the extension’s Pairing and settings page.", 42, 350, 650)
			labelWide("Keep this app open while sharing.", 42, 380, 650)
			button(4065, "Back to sharing", 42, 420, 210)

		case 5:
			if releaseChannel == "developer" {
				button(270, "Browse developer releases", 42, 202, 266)
				labelWide("Install developer builds manually from GitHub.", 42, 261, 820)
			} else {
				button(270, "Check for updates", 42, 202, 220)
				button(271, "Update FractureOS", 280, 202, 230)
				labelWide("Windows app updates verify downloads and reopen the app when ready.", 42, 261, 820)
			}
			button(272, "Update TomTom", 42, 322, 220)
			button(273, "Latest TomTom beta…", 42, 382, 244)
			labelWide("Install a device beta over USB Ethernet, directly or through your hub.", 42, 425, 820)
		}
		syncViewport()
		if sampleOnly {
			for _, id := range []int{227, 3338} {
				if control := fields[id]; control != 0 {
					user32.NewProc("EnableWindow").Call(control, 0)
				}
			}
		}
		if pageIndex == 1 {
			if wallpaperView {
				loadGallery(true)
			} else {
				updateClockSample(0)
			}
		}
		invalidate()
	}
	runCommand := func(command string) {
		async(func() (string, error) {
			conf, e := readConfig()
			if e != nil {
				return "", e
			}
			return hubCall(conf, command)
		})
	}
	confirmAddon := func(title, body string) bool {
		result, _, _ := user32.NewProc("MessageBoxW").Call(hwnd, uintptr(unsafe.Pointer(wide(body))), uintptr(unsafe.Pointer(wide(title))), 0x124)
		return result == 6
	}
	showAddonMessage := func(note string, err error) {
		if err != nil {
			note = err.Error()
		}
		addonNote = note
		invalidate()
	}
	performAddon := func(request addonRequest, note string) {
		if addonPending {
			return
		}
		if addonPreview {
			if request.Action != "run" {
				if err := updateAddons(demoAddons, request); err != nil {
					showAddonMessage("", err)
					return
				}
				addonNote = note
				buildPage()
				return
			}
			item := demoAddons[request.ID]
			if _, err := addonCommand(item, request.Run); err != nil {
				showAddonMessage("", err)
				return
			}
			if (request.Run == "focus" || request.Run == "break") && !request.Replace && time.Until(demoTimerEnd) > 0 {
				if !confirmAddon("Replace the running countdown?", "A countdown is already running. Starting this one replaces it.") {
					return
				}
			}
			switch request.Run {
			case "revert":
				demoPalette = item.PreviousTheme
				item.PreviousTheme = ""
				demoAddons[request.ID] = item
				addonNote = note
				buildPage()
				return
			case "focus":
				demoTimerEnd = time.Now().Add(time.Duration(item.Package.Focus) * time.Minute)
			case "break":
				demoTimerEnd = time.Now().Add(time.Duration(item.Package.Break) * time.Minute)
			case "cancel":
				demoTimerEnd = time.Time{}
			case "apply":
				was := demoPalette
				if was == "" {
					was = "teal"
				}
				if was != item.Package.Palette {
					item.PreviousTheme = was
				}
				demoAddons[request.ID] = item
				demoPalette = item.Package.Palette
				addonNote = note
				buildPage()
				return
			}
			showAddonMessage(note, nil)
			return
		}
		addonPending = true
		showAddonMessage("Working…", nil)
		go func() {
			var err error
			if request.Action == "run" {
				var conf Config
				var library map[string]installedAddon
				if conf, err = readConfig(); err == nil {
					library, err = loadAddons(configDir())
				}
				if err == nil {
					item, ok := library[request.ID]
					if !ok {
						err = fmt.Errorf("this add-on was removed. Reload the library.")
					} else {
						err = runAddon(windowCtx, configDir(), conf, item, request)
					}
				}
			} else {
				_, _, err = changeAddonLibrary(windowCtx, configDir(), request)
			}
			result := addonResult{changed: err == nil && (request.Action != "run" || request.Run == "apply" || request.Run == "revert")}
			var busy countdownRunning
			if errors.As(err, &busy) {
				again := request
				again.Replace = true
				result.replace, result.done = &again, note
				note = busy.Error()
			} else if err != nil {
				note = err.Error()
			}
			result.message = note
			mu.Lock()
			addonResponse = result
			ok := alive
			mu.Unlock()
			if ok {
				user32.NewProc("PostMessageW").Call(hwnd, wmAddonAction, 0, 0)
			}
		}()
	}
	dashboardWindowHandler = func(wnd uintptr, m uint32, wp, lp uintptr) uintptr {
		switch m {
		case wmOpenDashboard:
			minimized, _, _ := user32.NewProc("IsIconic").Call(wnd)
			if minimized != 0 {
				user32.NewProc("ShowWindow").Call(wnd, 9)
			}
			user32.NewProc("SetForegroundWindow").Call(wnd)
			return 0
		case 0x24:
			info := (*winMinMaxInfo)(comPointer(lp))
			info.MinTrackSize = winPoint{X: 500, Y: 350}
			return 0
		case 0x114, 0x115: // WM_HSCROLL, WM_VSCROLL
			if lp == 0 {
				if m == 0x115 {
					scrollViewport(wp & 0xffff)
				}
				return 0
			}
			if pageIndex == 1 && !wallpaperView && lp == fields[2208] {
				switch wp & 0xffff {
				case 0, 2, 6:
					scrollEditor(editorScroll - 1)
				case 1, 3, 7:
					scrollEditor(editorScroll + 1)
				case 4, 5:
					scrollEditor(int(wp >> 16))
				}
			}
			return 0
		case 0x111:
			id := int(wp & 0xffff)
			notifyCode := wp >> 16
			if notifyCode == 1 {
				switch id {
				case 4535:
					items := sortedAddons(addonState)
					if index := sourceIndex(4535); index >= 0 && index < len(items) {
						addonSelected = items[index].Package.ID
						addonNote = ""
						buildPage()
						user32.NewProc("SetFocus").Call(fields[4535])
					}
					return 0
				case 4030:
					loadScreenSources()
					updateForwardingButtons()
					return 0
				case 4044:
					preference := map[int]string{1: "keep", 2: "stop"}[sourceIndex(4044)]
					c.MirrorCloseAction = preference
					if _, err := updateConfig(func(conf *Config) { conf.MirrorCloseAction = preference }); err != nil {
						mu.Lock()
						message = err.Error()
						mu.Unlock()
						invalidate()
					}
					return 0
				case 4051:
					updateAudioControls()
					return 0
				case 3331:
					deviceQuietControls()
					return 0
				case 220, 221, 222, 2204, 2207:
					updateClockSample(id)
					return 0
				case 2201:
					index, _, _ := user32.NewProc("SendMessageW").Call(fields[id], 0x147, 0, 0)
					if index < uintptr(len(gallery.options)) {
						selectWallpaper(int(index))
					}
					return 0
				}
			}
			if id == 2480 && notifyCode == 1 {
				index, _, _ := user32.NewProc("SendMessageW").Call(fields[2480], 0x147, 0, 0)
				if index > 0 && index <= uintptr(len(displayedPlaces)) {
					place := displayedPlaces[index-1]
					user32.NewProc("SetWindowTextW").Call(fields[241], uintptr(unsafe.Pointer(wide(strconv.FormatFloat(place.Latitude, 'f', 4, 64)))))
					user32.NewProc("SetWindowTextW").Call(fields[242], uintptr(unsafe.Pointer(wide(strconv.FormatFloat(place.Longitude, 'f', 4, 64)))))
				}
				return 0
			}
			if id == 290 && notifyCode == 1 {
				if sourceIndex(290) == 1 && (c.Token == "" || c.Fingerprint == "" || effectiveConnectionMode(c) != "hub") {
					pairingDetails = true
				}
				updateDetails()
				syncViewport()
				return 0
			}
			if pageIndex == dashboardDevicePage && (id == 223 || id == 224) && notifyCode == 0x300 {
				invalidate()
			}
			if notifyCode != 0 {
				return 0
			}
			if id == 4080 && pageIndex == dashboardDeveloperPage {
				next, err := updateConfig(func(current *Config) { current.DeveloperMode = !current.DeveloperMode })
				mu.Lock()
				if err != nil {
					message = err.Error()
				} else if next.DeveloperMode {
					message = "Developer mode on"
				} else {
					message = "Developer mode off"
				}
				mu.Unlock()
				buildPage()
				return 0
			}
			if toggle, ok := toggles[id]; ok {
				toggle.on = !toggle.on
				setToggle(id, toggle)
				if id == 225 {
					invalidate()
				}
				if id == 281 {
					noticeControls()
				}
				if id == 3330 {
					deviceQuietControls()
				}
				if id == 4613 {
					runCommand(fmt.Sprintf("dynamic-brightness %d", boolNumber(toggle.on)))
				}
				return 0
			}
			if id == dashboardBackID && smallWindow {
				target := 0
				switch pageIndex {
				case dashboardDeveloperPage:
					pageIndex, target = 2, 3018
				case 3, dashboardAgendaPage, dashboardMediaPage, dashboardSensorsPage:
					pageIndex, target = cataloguePage, 3000+cataloguePage
				case dashboardAddonsPage, dashboardInstalledAddonsPage, dashboardAddonSettingsPage:
					pageIndex, target = cataloguePage, 4530
				default:
					menuOpen = true
					target = 100 + dashboardNavIndex(pageIndex)
				}
				scrollY = 0
				buildPage()
				user32.NewProc("SetFocus").Call(fields[target])
				return 0
			}
			if id >= 100 && id < 100+len(dashboardNav) {
				menuOpen = false
				scrollY = 0
				wallpaperView = false
				pageIndex = dashboardNav[id-100].page
				appStart = 0
				cataloguePage = dashboardAppsPage
				noticeSection, noticeEditor = 0, 0
				buildPage()
				return 0
			}
			if id >= 3000 && id <= 3025 {
				target := id - 3000
				if (target == dashboardAppsPage || target == dashboardEnabledPage) && (pageIndex == dashboardAppsPage || pageIndex == dashboardEnabledPage) {
					appStart = 0
				}
				toWallpaper := target == 25
				if toWallpaper {
					target = 1
				}
				if pageIndex == target && wallpaperView == toWallpaper {
					return 0
				}
				wallpaperView, pageIndex = toWallpaper, target
				noticeSection, noticeEditor = 0, 0
				buildPage()
				return 0
			}
			switch id {
			case 201, 202, 203:
				selectedProfile = []string{"minimal", "desk", "bedside"}[id-201]
				profileChanged = true
				for i := 201; i <= 203; i++ {
					user32.NewProc("InvalidateRect").Call(fields[i], 0, 0)
				}
				invalidate()
			case 211:
				v, e := strconv.Atoi(get(210))
				if e == nil && v > 0 && v <= 1440 {
					runCommand(fmt.Sprintf("timer %d", v*60))
				} else {
					user32.NewProc("MessageBoxW").Call(wnd, uintptr(unsafe.Pointer(wide("Enter a whole number from 1 to 1440 minutes."))), uintptr(unsafe.Pointer(wide("Set a timer"))), 0x30)
				}
			case 212:
				runCommand("timer 0")
			case 213:
				refresh()
			case 294:
				pairingDetails = !pairingDetails
				updateDetails()
				syncViewport()
			case 216:
				mu.Lock()
				st, at := state, lastSuccess
				mu.Unlock()
				details := "Waiting for your TomTom. Open Connection to check the setup."
				if !at.IsZero() {
					value := func(n int, unit string) string {
						if n < 0 {
							return "Unavailable"
						}
						return fmt.Sprintf("%d%s", n, unit)
					}
					temperature := "Unavailable"
					if st.TemperatureCPU > -1000 {
						temperature = fmt.Sprintf("%.1f °C", float64(st.TemperatureCPU)/10)
					}
					details = fmt.Sprintf("Last update at %s\n\nTomTom software   %s\nCPU   %s\nMemory   %s\nCPU temperature   %s\nTraffic   %s", at.Format("15:04:05"), st.Version, value(st.CPU, "%"), value(st.RAM, "%"), temperature, value(st.Traffic, " KiB/s"))
				}
				user32.NewProc("MessageBoxW").Call(wnd, uintptr(unsafe.Pointer(wide(details))), uintptr(unsafe.Pointer(wide("Connection details"))), 0x40)
			case 293:
				fingerprint, original := strings.TrimSpace(get(231)), strings.TrimSpace(get(230))
				async(func() (string, error) {
					ctx, cancel := context.WithTimeout(windowCtx, 30*time.Second)
					defer cancel()
					found, err := discoverPairedHub(ctx, fingerprint, original)
					if err != nil {
						return "", err
					}
					mu.Lock()
					discoveredHub, discoveryOriginal = found, original
					mu.Unlock()
					return "Paired hub found. Review the address and save the connection.", nil
				})
			case 4072:
				address := c.Device
				vendor, product, err := parseExperimentalUSBIDs([]string{strings.TrimSpace(get(4070)), strings.TrimSpace(get(4071))})
				async(func() (string, error) {
					if err != nil {
						return "", err
					}
					exe, err := os.Executable()
					if err != nil {
						return "", err
					}
					// Open a console for the staging tool's confirmation and progress.
					cmd := exec.Command(filepath.Join(filepath.Dir(exe), "fracture-hub.exe"),
						"device", "usb-trial", fmt.Sprintf("0x%04x", vendor), fmt.Sprintf("0x%04x", product), address)
					cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x10}
					if err := cmd.Start(); err != nil {
						return "", err
					}
					go cmd.Wait()
					return "Confirm the timed trial in the console, then save this connection.", nil
				})
			case 4032:
				loadScreenSources()
				updateForwardingButtons()
			case 4034:
				index := sourceIndex(4031)
				if index >= 0 && index < len(screenSources) {
					source := screenSources[index]
					if screenMode() == 2 {
						crop, e := parseMirrorCrop([]string{get(4040), get(4041), get(4042), get(4043)})
						if e != nil {
							mu.Lock()
							message = e.Error()
							mu.Unlock()
							invalidate()
							return 0
						}
						source.crop = crop
						source.title += " region"
					}
					checkCtx, cancel := context.WithTimeout(windowCtx, 3*time.Second)
					raw, checkErr := hubRequestContext(checkCtx, c, "/api/mirror/stats", struct{}{})
					cancel()
					if checkErr != nil {
						mu.Lock()
						message = "Could not check whether the TomTom is occupied: " + checkErr.Error()
						mu.Unlock()
						invalidate()
						return 0
					}
					var report mirrorReport
					if err := json.Unmarshal([]byte(raw), &report); err != nil {
						mu.Lock()
						message = "Could not check whether the TomTom is occupied: " + err.Error()
						mu.Unlock()
						invalidate()
						return 0
					}
					override := false
					if report.Active {
						choice, _, _ := user32.NewProc("MessageBoxW").Call(
							wnd,
							uintptr(unsafe.Pointer(wide("The TomTom is already showing another stream. If you continue, that share will stop and this one will replace it.\n\nDo you want to switch?"))),
							uintptr(unsafe.Pointer(wide("Replace current screen share?"))),
							4|0x30|0x100,
						)
						if choice != 6 {
							return 0
						}
						override = true
					}
					forwarding.start(c, source, checked(4033), override)
					updateForwardingButtons()
				}
			case 4035:
				forwarding.stop()
			case 4036:
				if folder := forwarding.snapshot().folder; folder != "" {
					_ = openURL(folder)
				}
			case 4054:
				enabled := checked(4050)
				volume, _ := strconv.Atoi(get(4053))
				source := "windows"
				if sourceIndex(4051) == 1 {
					source = "linux"
				}
				endpoint := selectedOutput()
				next := AudioConfig{Enabled: enabled, Source: source, Volume: volume}
				async(func() (string, error) {
					if err := validateAudio(next); err != nil {
						return "", err
					}
					conf, err := readConfig()
					if err != nil {
						return "", err
					}
					if source == "windows" && enabled {
						if err := setAudioDevice(&conf, endpoint); err != nil {
							return "", fmt.Errorf("Playback device unavailable. Refresh outputs and select a device")
						}
						endpoint = conf.WindowsAudioEndpoint
					}
					q, err := integrationGetContext(windowCtx, conf)
					if err != nil {
						return "", err
					}
					q.Audio = &next
					// Select the capture device before enabling the audio worker.
					var previous string
					if source == "windows" {
						if _, err = updateConfig(func(current *Config) {
							previous = current.WindowsAudioEndpoint
							current.WindowsAudioEndpoint = endpoint
						}); err != nil {
							return "", err
						}
					}
					if err = integrationSave(conf, q); err != nil {
						if source == "windows" && previous != endpoint {
							_, rollbackErr := updateConfig(func(current *Config) {
								if current.WindowsAudioEndpoint == endpoint {
									current.WindowsAudioEndpoint = previous
								}
							})
							if rollbackErr != nil {
								return "", fmt.Errorf("could not restore playback device after %v: %w", err, rollbackErr)
							}
						}
						return "", err
					}
					mu.Lock()
					integrations = q
					appsLoaded = true
					appsRevision++
					mu.Unlock()
					return "Audio forwarding settings saved", nil
				})
			case 4038:
				if driverKitHas(filepath.Join("display", "MttVDD.inf")) {
					async(func() (string, error) {
						return "After setup, select Extend in Display settings, then refresh the list.", installBundledDriver("display")
					})
				} else {
					_ = openURL("https://github.com/VirtualDrivers/Virtual-Display-Driver/releases/latest")
				}
			case 4037:
				_ = openURL("ms-settings:display")
			case 4057:
				loadAudioOutputs(selectedOutput())
			case 4055:
				_ = openURL("ms-settings:apps-volume")
			case 4056:
				if driverKitHas("VBCABLE_Driver_Pack46.zip") {
					async(func() (string, error) {
						return "After VB-CABLE setup, refresh outputs and select CABLE Input.", installBundledDriver("audio")
					})
				} else {
					_ = openURL("https://vb-audio.com/Cable/")
				}
			case 4064:
				pageIndex = dashboardExtensionPage
				buildPage()
			case 4065:
				pageIndex = dashboardScreenPage
				buildPage()
			case 4062:
				ready, hostErr := chromeExtensionServerState()
				if !ready {
					if hostErr == "" {
						hostErr = "The Windows extension service is starting. Try again in a moment."
					}
					user32.NewProc("SetWindowTextW").Call(fields[4060], uintptr(unsafe.Pointer(wide("Unavailable: "+noticeText(hostErr, 72)))))
					user32.NewProc("SetWindowTextW").Call(fields[4061], uintptr(unsafe.Pointer(wide(""))))
					return 0
				}
				code, err := issueChromePairingCode()
				if err != nil {
					user32.NewProc("SetWindowTextW").Call(fields[4060], uintptr(unsafe.Pointer(wide("Could not create pairing code: "+noticeText(err.Error(), 48)))))
					user32.NewProc("SetWindowTextW").Call(fields[4061], uintptr(unsafe.Pointer(wide(""))))
					return 0
				}
				user32.NewProc("SetWindowTextW").Call(fields[4060], uintptr(unsafe.Pointer(wide("Ready · code expires in 5 minutes"))))
				user32.NewProc("SetWindowTextW").Call(fields[4061], uintptr(unsafe.Pointer(wide(formatChromePairingCode(code)))))
			case 4063:
				if err := revokeChromeExtensionPairing(); err != nil {
					user32.NewProc("SetWindowTextW").Call(fields[4060], uintptr(unsafe.Pointer(wide("Could not revoke pairing: "+noticeText(err.Error(), 48)))))
					return 0
				}
				user32.NewProc("SetWindowTextW").Call(fields[4060], uintptr(unsafe.Pointer(wide("Pairing revoked · existing extension access removed"))))
				user32.NewProc("SetWindowTextW").Call(fields[4061], uintptr(unsafe.Pointer(wide(""))))

			case 214:
				exe, _ := os.Executable()
				cmd := exec.Command(exe, "web")
				if cmd.Start() == nil {
					go cmd.Wait()
				}
			case 227, 3338:
				if sampleOnly {
					return 0
				}
				var commands []string
				if id == 3338 {
					commands = []string{"brightness " + get(223), "offset " + get(224),
						fmt.Sprintf("feature telemetry %d", boolNumber(checked(225))), fmt.Sprintf("feature media %d", boolNumber(checked(226)))}
					if fields[228] != 0 {
						commands = append(commands, "ui-timeout menu "+get(228))
					}
					if profileChanged {
						commands = append(commands, "profile "+selectedProfile)
					}
				} else {
					appearance, _, _ := user32.NewProc("SendMessageW").Call(fields[222], 0x147, 0, 0)
					commands = []string{"face " + get(220), "theme " + get(221), fmt.Sprintf("feature appearance %d", appearance)}
				}
				switch get(2204) {
				case "Show only the hour at :00":
					commands = append(commands, "face-set hour_only 1")
				case "Show hour and minutes at :00":
					commands = append(commands, "face-set hour_only 0")
				}
				if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(fields[2207]); enabled != 0 {
					format := map[string]string{"Face default": "0", "12 hour (AM/PM)": "12", "24 hour": "24"}[get(2207)]
					commands = append(commands, "clock-format "+format)
				}
				for _, cmd := range commands {
					if err := validateCommand(cmd); err != nil {
						mu.Lock()
						message = err.Error()
						mu.Unlock()
						invalidate()
						return 0
					}
				}
				async(func() (string, error) {
					conf, e := readConfig()
					if e != nil {
						return "", e
					}
					for _, cmd := range commands {
						if _, e = hubCall(conf, cmd); e != nil {
							return "", e
						}
					}
					out, e := hubCallContext(windowCtx, conf, "status")
					var updated dashboardStatus
					if e == nil && json.Unmarshal([]byte(out), &updated) == nil {
						mu.Lock()
						state, lastSuccess = updated, time.Now()
						mu.Unlock()
					}
					return "TomTom settings saved", nil
				})
			case 2209:
				scrollEditor(1 - editorScroll)
			case 2210:
				buildPage()
			case 2213, 2214:
				settingsSample = id == 2214
				updateClockSample(0)
			case 2220, 2221, 2222, 2223:
				comboID := 220 + (id-2220)/2
				step := -1
				if id%2 == 1 {
					step = 1
				}
				field := fields[comboID]
				index, _, _ := user32.NewProc("SendMessageW").Call(field, 0x147, 0, 0)
				count, _, _ := user32.NewProc("SendMessageW").Call(field, 0x146, 0, 0)
				if count > 0 && index < count {
					next := (int(index) + step + int(count)) % int(count)
					user32.NewProc("SendMessageW").Call(field, 0x14e, uintptr(next), 0)
					updateClockSample(comboID)
				}
			case 2211:
				selectWallpaper(gallery.selected - 1)
			case 2212:
				selectWallpaper(gallery.selected + 1)
			case 2202:
				if len(gallery.options) != 0 {
					choice, style, conf := gallery.options[gallery.selected], gallery.settings, c
					async(func() (string, error) { return applyNativeWallpaper(windowCtx, conf, style, choice) })
				}
			case 3320, 3321, 3322, 3323:
				noticeSection, noticeEditor = id-3320, 0
				noticeControls()
			case 3310, 3311:
				noticeEditor = 284
				if id == 3311 {
					noticeEditor = 251
				}
				noticeControls()
				user32.NewProc("SetFocus").Call(fields[noticeEditor])
			case 3312:
				focus := 3310
				if noticeEditor == 251 {
					focus = 3311
				}
				noticeEditor = 0
				noticeControls()
				user32.NewProc("SetFocus").Call(fields[focus])
			case 3337:
				enabled := checked(3330)
				action := 1
				if get(3331) == "Switch to Bedside" {
					action = 2
				}
				start, okStart := clockMinutes(strings.TrimSpace(get(3332)))
				end, okEnd := clockMinutes(strings.TrimSpace(get(3333)))
				level, err := strconv.Atoi(get(3334))
				mu.Lock()
				st := state
				mu.Unlock()
				if !enabled && (!okStart || !okEnd || start == end) {
					start, end = st.QuietStart, st.QuietEnd
					if start == end {
						start, end = 1320, 420
					}
				}
				if (!enabled || action != 2) && (err != nil || level < 1 || level > 100) {
					level = st.BedsideBrightness
					if level < 1 {
						level = 5
					}
				}
				mode := action * boolNumber(enabled)
				schedule := fmt.Sprintf("quiet-hours %d,%d,%d,%d", mode, start, end, level)
				if st.QuietAction != 0 {
					schedule += fmt.Sprintf(",%d", action)
				}
				hasMute, mute := fields[3335] != 0, checked(3335)
				if enabled && (!okStart || !okEnd) {
					schedule = "invalid"
				}
				async(func() (string, error) {
					if err := validateCommand(schedule); err != nil {
						return "", fmt.Errorf("choose different 24-hour times and brightness from 1–100")
					}
					conf, e := readConfig()
					if e != nil {
						return "", e
					}
					if _, e = hubCall(conf, schedule); e != nil {
						return "", e
					}
					if hasMute {
						if _, e = hubCall(conf, fmt.Sprintf("mute %d", boolNumber(mute))); e != nil {
							return "", e
						}
					}
					out, e := hubCall(conf, "status")
					if e == nil {
						var updated dashboardStatus
						if json.Unmarshal([]byte(out), &updated) == nil {
							mu.Lock()
							state = updated
							mu.Unlock()
						}
					}
					return "Quiet hours saved", nil
				})
			case 4501, 4502:
				if id == 4501 {
					appStart = max(0, appStart-4)
				} else {
					appStart += 4
				}
				buildPage()
			case 4503:
				conf := c
				async(func() (string, error) {
					q, err := integrationGetContext(windowCtx, conf)
					mu.Lock()
					appsLoaded = err == nil
					appsRevision++
					if err == nil {
						integrations = q
					}
					mu.Unlock()
					return "Apps refreshed", err
				})
			case 4510:
				enabled, loc := checked(4504), checked(4506)
				feed, count, days, reminder := get(4505), get(4507), get(4508), get(4509)
				conf := c
				async(func() (string, error) {
					q, err := integrationGetContext(windowCtx, conf)
					if err != nil {
						return "", err
					}
					if q.Agenda == nil {
						return "Update the hub to use Agenda", nil
					}
					agenda, err := agendaFromEditor(*q.Agenda, enabled, loc, feed, count, days, reminder)
					if err != nil {
						return "", err
					}
					q.Agenda = &agenda
					if err = integrationSave(conf, q); err != nil {
						return "", err
					}
					mu.Lock()
					integrations = q
					appsLoaded = true
					appsRevision++
					mu.Unlock()
					return "Agenda saved", nil
				})
			case 3316:
				temperature := checked(236)
				async(func() (string, error) {
					_, err := updateConfig(func(conf *Config) { conf.WindowsTemperature = temperature })
					return "Temperature settings saved", err
				})
			case 3315:
				media, track, lyrics := checked(233), checked(234), checked(262)
				canSaveLyrics, _, _ := user32.NewProc("IsWindowEnabled").Call(fields[262])
				conf := c
				async(func() (string, error) {
					if canSaveLyrics != 0 {
						q, err := integrationGetContext(windowCtx, conf)
						if err != nil {
							return "", err
						}
						q.LyricsEnabled = &lyrics
						if err = integrationSave(conf, q); err != nil {
							return "", err
						}
						mu.Lock()
						integrations = q
						appsLoaded = true
						appsRevision++
						mu.Unlock()
					}
					_, err := updateConfig(func(conf *Config) {
						conf.MediaEnabled, conf.MediaStatus = media, track
					})
					return "Music settings saved", err
				})
			case 4530:
				if isAddonPage() {
					pageIndex = cataloguePage
				} else {
					pageIndex = dashboardAddonsPage
				}
				addonNote = ""
				buildPage()
			case 4531:
				if addonPending {
					return 0
				}
				addonPreview = !addonPreview
				addonSelected, addonNote = "", ""
				demoAddons = map[string]installedAddon{}
				demoTimerEnd, demoPalette = time.Time{}, ""
				buildPage()
			case 4532:
				addonNote = ""
				buildPage()
			case 4533, 4534:
				if addonPending {
					return 0
				}
				path, err := addonFileDialog(hwnd, id == 4534)
				if err != nil {
					showAddonMessage("", err)
				} else if path != "" && id == 4534 {
					showAddonMessage("Example saved", saveExampleAddon(path))
				} else if path != "" {
					pkg, err := readAddonPackageFile(path)
					if err != nil {
						showAddonMessage("", err)
						return 0
					}
					action := fmt.Sprintf("Starts a %d-minute focus session or %d-minute break when you choose Start.", pkg.Focus, pkg.Break)
					if pkg.Kind == addonTheme {
						action = "Sets the " + pkg.Palette + " palette when you choose Apply."
					}
					if confirmAddon("Import "+pkg.Name+"?", "Author listed in file: "+pkg.Author+"\n\n"+action) {
						performAddon(addonRequest{Action: "import", Package: &pkg}, "Add-on imported")
					}
				}
			case 4536:
				pageIndex = dashboardAddonSettingsPage
				buildPage()
			case 4537:
				enabled := !addonState[addonSelected].Enabled
				note := "Add-on disabled"
				if enabled {
					note = "Add-on enabled"
				}
				performAddon(addonRequest{Action: "enable", ID: addonSelected, Enabled: &enabled}, note)
			case 4538:
				item := addonState[addonSelected]
				effect := "An applied palette stays in place until you change it."
				if item.Package.Kind == addonTimer {
					effect = "A running countdown continues. To stop it, cancel it first in App settings or use My TomTom → Timers & alarm."
				}
				if !addonPending && confirmAddon("Uninstall "+item.Package.Name+"?", "This removes the add-on and its saved settings.\n\n"+effect) {
					performAddon(addonRequest{Action: "uninstall", ID: addonSelected}, "Add-on uninstalled")
				}
			case 4539:
				pageIndex = dashboardAddonsPage
				buildPage()
			case 4540, 4541:
				pkg := bundledAddons[id-4540]
				if _, installed := addonState[pkg.ID]; installed {
					addonSelected, pageIndex = pkg.ID, dashboardAddonSettingsPage
					buildPage()
				} else {
					performAddon(addonRequest{Action: "install", ID: pkg.ID}, "Add-on installed")
				}
			case 4544:
				focus, _ := strconv.Atoi(strings.TrimSpace(get(4542)))
				rest, _ := strconv.Atoi(strings.TrimSpace(get(4543)))
				performAddon(addonRequest{Action: "settings", ID: addonSelected, Focus: focus, Break: rest}, "Timer settings saved")
			case 4545, 4546, 4547, 4548, 4549:
				item := addonState[addonSelected]
				if (id == 4545 || id == 4546) && (get(4542) != strconv.Itoa(item.Package.Focus) || get(4543) != strconv.Itoa(item.Package.Break)) {
					showAddonMessage("Save the edited durations before starting.", nil)
					return 0
				}
				actions := [...]string{"focus", "break", "cancel", "apply", "revert"}
				notes := [...]string{"Focus countdown started", "Break countdown started", "Countdown cancelled", "Palette applied", "Previous colours restored"}
				performAddon(addonRequest{Action: "run", ID: addonSelected, Run: actions[id-4545]}, notes[id-4545])
			case 2203, 2205, 2490, 3318:
				route := map[int]string{2203: "appearance/wallpaper", 2205: "appearance/studio", 2490: "integrations/agenda", 3318: "device/timers"}[id]
				async(func() (string, error) {
					exe, err := os.Executable()
					if err != nil {
						return "", err
					}
					cmd := exec.Command(exe, "web", route)
					if err = cmd.Start(); err != nil {
						return "", err
					}
					go cmd.Wait()
					return "Opened in your browser", nil
				})
			case 235:
				next, err := readConfig()
				if err != nil {
					mu.Lock()
					message = err.Error()
					mu.Unlock()
					invalidate()
					return 0
				}
				mode := sourceIndex(290)
				if mode != 2 {
					next.RawUSBVendor, next.RawUSBProduct = 0, 0
				}
				next.ConnectionMode = "direct"
				if mode == 1 {
					next.ConnectionMode = "hub"
				}
				if mode == 2 && releaseChannel == "developer" && c.DeveloperMode {
					vendor, product, err := parseExperimentalUSBIDs([]string{strings.TrimSpace(get(4070)), strings.TrimSpace(get(4071))})
					if err != nil {
						mu.Lock()
						message = "Enter both USB IDs, for example 0x1234. Use the IDs from the TomTom trial."
						mu.Unlock()
						invalidate()
						return 0
					}
					next.RawUSBVendor, next.RawUSBProduct = vendor, product
				}
				if dev := strings.TrimSpace(get(291)); dev != "" {
					next.Device = dev
				}
				next.Hub = strings.TrimSpace(get(230))
				next.Fingerprint = strings.TrimSpace(get(231))
				if v := get(232); v != "" {
					next.Token = v
				}
				if fields[292] != 0 {
					next.HubMetrics = checked(292)
				}
				if next.ConnectionMode == "direct" {
					configureDirectConnection(&next)
					user32.NewProc("SetWindowTextW").Call(fields[230], uintptr(unsafe.Pointer(wide(next.Hub))))
				}
				if e := saveConfig(next); e != nil {
					mu.Lock()
					message = e.Error()
					mu.Unlock()
				} else {
					c = next
					user32.NewProc("SetWindowTextW").Call(fields[232], uintptr(unsafe.Pointer(wide(""))))
					mu.Lock()
					message = "Connection saved"
					lastSuccess = time.Time{}
					state = dashboardStatus{}
					appsLoaded = false
					integrations = IntegrationSettings{Weather: defaultWeather()}
					mu.Unlock()

				}
				invalidate()
			case 237:
				async(func() (string, error) {
					e := installPawnModules()
					return "Signed sensor modules ready. Install PawnIO, then check the sensor.", e
				})
			case 238:
				_ = openURL("https://pawnio.eu/")
			case 261:
				c.WindowsTemperature = true
				toggle := toggles[236]
				toggle.on = true
				setToggle(236, toggle)
				async(func() (string, error) {
					e := authorizeSensor()
					return "Approve the sensor helper in Windows, then use Check sensor. The app stays open.", e
				})
			case 270:
				if releaseChannel == "developer" {
					_ = openURL("https://github.com/sepisotoni/FractureOS-v3/releases?q=dev-v")
					return 0
				}
				async(func() (string, error) {
					offer, e := checkUpdate(context.Background())
					if e != nil {
						return "", e
					}
					if offer.Available {
						return "Available: " + offer.Version + ". Click Update FractureOS to install.", nil
					}
					return "Already up to date (" + version + ")", nil
				})
			case 271:
				if forwarding.snapshot().running {
					answer, _, _ := user32.NewProc("MessageBoxW").Call(wnd, uintptr(unsafe.Pointer(wide("FractureOS will close and reopen. Any active shares will stop. Continue?"))), uintptr(unsafe.Pointer(wide("Update the Windows app?"))), 4|0x20|0x100)
					if answer != 6 {
						return 0
					}
				}
				async(func() (string, error) { return installUpdate(context.Background()) })
			case 272, 273:
				if experimentalWinUSB(c) {
					mu.Lock()
					message = "Use USB Ethernet or your hub to update the TomTom."
					mu.Unlock()
					invalidate()
					return 0
				}
				if id == 272 {
					answer, _, _ := user32.NewProc("MessageBoxW").Call(wnd, uintptr(unsafe.Pointer(wide("Install the TomTom software matching this Windows app? Keep the TomTom connected and leave FractureOS open until the update finishes."))), uintptr(unsafe.Pointer(wide("Update your TomTom?"))), 4|0x20|0x100)
					if answer != 6 {
						return 0
					}
				}
				mu.Lock()
				if busy {
					mu.Unlock()
					return 0
				}
				message = "Preparing the TomTom update… Keep it connected."
				mu.Unlock()
				invalidate()
				async(func() (string, error) {
					reportProgress := func(step string) {
						mu.Lock()
						message = step + " · Keep your TomTom connected."
						ok := alive
						mu.Unlock()
						if ok {
							user32.NewProc("PostMessageW").Call(hwnd, 0x8002, 0, 0)
						}
					}
					conf, err := readConfig()
					if err != nil {
						return "", err
					}
					if id == 273 {
						ctx := context.Background()
						offer, err := checkDeviceBetaViaHub(ctx, conf)
						if err != nil {
							return "", err
						}
						if !offer.Available {
							return fmt.Sprintf("TomTom %s is up to date. Latest beta: %s.", offer.Current, offer.Version), nil
						}
						prompt := fmt.Sprintf("Install TomTom beta %s over %s? Stop sharing and keep the TomTom connected until it finishes.", offer.Version, offer.Current)
						answer, _, _ := user32.NewProc("MessageBoxW").Call(wnd, uintptr(unsafe.Pointer(wide(prompt))), uintptr(unsafe.Pointer(wide("Update your TomTom?"))), 4|0x20|0x100)
						if answer != 6 {
							return "TomTom update canceled.", nil
						}
						err = deviceUpdateFromRelease(ctx, conf, reportProgress, hubRequestContext, time.Second, "start-beta", "dev-"+offer.Version)
						if err != nil {
							return "", err
						}
						return "TomTom beta " + offer.Version + " installed.", nil
					}
					if effectiveConnectionMode(conf) == "hub" {
						if err := deviceUpdateViaHub(context.Background(), conf, reportProgress); err != nil {
							return "", fmt.Errorf("TomTom update failed: %w", err)
						}
						return "TomTom update complete. Your settings were kept.", nil
					}
					output := &deviceProgress{progress: reportProgress}
					if err := deviceManagementWithIO(context.Background(), []string{"install"}, output, output, nil); err != nil {
						detail := output.diagnostics()
						if i := strings.LastIndex(detail, "\n"); i >= 0 {
							detail = strings.TrimSpace(detail[i+1:])
						}
						if detail == "" || strings.HasPrefix(detail, "FRACTURE_PROGRESS ") {
							detail = err.Error()
						}
						return "", fmt.Errorf("TomTom update failed: %s", detail)
					}
					return "TomTom update complete. Your settings were kept.", nil
				})
			case 239:
				if authorizedSensorRunning() {
					mu.Lock()
					message = sensorStatusText()
					mu.Unlock()
					invalidate()
					return 0
				}
				async(func() (string, error) {
					exe, _ := os.Executable()
					out, e := exec.Command(exe, "pawnio-check").CombinedOutput()
					if e != nil {
						return "", fmt.Errorf("%s", strings.TrimSpace(string(out)))
					}
					return strings.TrimSpace(string(out)), nil
				})
			case 249:
				query := strings.TrimSpace(get(248))
				async(func() (string, error) {
					places, err := searchWeatherLocations(context.Background(), query)
					mu.Lock()
					placeResults, placeSearchComplete = places, true
					mu.Unlock()
					if err != nil {
						return "", err
					}
					if len(places) == 0 {
						return "No matching places", nil
					}
					return "Choose a matching place, then save weather", nil
				})
			case 247:
				developer := c.DeveloperMode
				placeSelected := sourceIndex(2480) > 0
				weather := WeatherConfig{Enabled: checked(240)}
				vals := []*float64{&weather.Latitude, &weather.Longitude, &weather.Hot, &weather.Cold, &weather.Wind}
				for i, dst := range vals {
					v, e := strconv.ParseFloat(get(241+i), 64)
					if e != nil {
						mu.Lock()
						message = "Enter valid weather numbers"
						mu.Unlock()
						invalidate()
						return 0
					}
					*dst = v
				}
				mode := 1
				if get(246) == "Off" {
					mode = 0
				} else if get(246) == "Always" {
					mode = 2
				}
				async(func() (string, error) {
					conf, e := readConfig()
					if e != nil {
						return "", e
					}
					q, e := integrationGet(conf)
					if e != nil {
						return "", e
					}
					if !developer {
						weather.Hot, weather.Cold, weather.Wind = q.Weather.Hot, q.Weather.Cold, q.Weather.Wind
						if !placeSelected {
							weather.Latitude, weather.Longitude = q.Weather.Latitude, q.Weather.Longitude
						}
					}
					q.Weather = weather
					if e = integrationSave(conf, q); e != nil {
						return "", e
					}
					if _, e = hubCall(conf, fmt.Sprintf("feature weather %d", mode)); e != nil {
						return "", e
					}
					mu.Lock()
					integrations = q
					appsLoaded = true
					state.Weather = mode
					mu.Unlock()
					return "Weather saved", nil
				})
			case 253:
				notificationDuration := get(254)
				notifications := NotificationConfig{Enabled: checked(250), SoundEnabled: checked(285)}
				_, supportsMute := fields[286]
				muted := checked(286)
				notifications.Excluded = notificationAppList(get(251))
				notifications.Allowed = notificationAppList(get(284))
				notifications.AllowListOnly = checked(280)
				notifications.QuietHoursEnabled = checked(281)
				notifications.QuietStart = strings.TrimSpace(get(282))
				notifications.QuietEnd = strings.TrimSpace(get(283))
				if e := validateIntegrations(defaultWeather(), notifications); e != nil {
					mu.Lock()
					message = e.Error()
					mu.Unlock()
					invalidate()
					return 0
				}
				bit := 0
				if checked(252) {
					bit = 1
				}
				enableWindows := checked(255)
				async(func() (string, error) {
					conf, e := readConfig()
					if e != nil {
						return "", e
					}
					q, e := integrationGet(conf)
					if e != nil {
						return "", e
					}
					if !notifications.QuietHoursEnabled && !validQuietTimes(notifications.QuietStart, notifications.QuietEnd) {
						notifications.QuietStart, notifications.QuietEnd = q.Notifications.QuietStart, q.Notifications.QuietEnd
					}
					q.Notifications = notifications
					if e = validateCommand("ui-timeout notification " + notificationDuration); e != nil {
						return "", e
					}
					if e = integrationSave(conf, q); e != nil {
						return "", e
					}
					if _, e = updateConfig(func(latest *Config) {
						latest.WindowsNotifications = enableWindows
					}); e != nil {
						return "", e
					}
					if _, e = hubCall(conf, fmt.Sprintf("feature notifications %d", bit)); e != nil {
						return "", e
					}
					mu.Lock()
					integrations = q
					appsLoaded = true
					appsRevision++
					mu.Unlock()
					if supportsMute {
						mute := 0
						if muted {
							mute = 1
						}
						if _, e = hubCall(conf, fmt.Sprintf("mute %d", mute)); e != nil {
							return "", e
						}
					}
					if _, e = hubCall(conf, "ui-timeout notification "+notificationDuration); e != nil {
						return "", e
					}

					return "Notification settings saved", nil
				})
			case 256:
				async(func() (string, error) {
					e := notificationPermission()
					if e != nil {
						return "", e
					}
					return "Windows access allowed. Enable forwarding above and save notification settings.", nil
				})
			case 257:
				if e := openURL("ms-settings:privacy-notifications"); e != nil {
					mu.Lock()
					message = e.Error()
					mu.Unlock()
					invalidate()
				}
			case 258:
				async(func() (string, error) {
					if e := notificationTestForward(); e != nil {
						return "", e
					}
					recordNotificationTestDelivered()
					return "Test notification sent to the hub and TomTom", nil
				})
			}
			return 0
		case 5: // WM_SIZE: release the optional preview while minimized.
			if wp != 1 && len(children) > 0 && !layingOutViewport {
				var client winRect
				user32.NewProc("GetClientRect").Call(wnd, uintptr(unsafe.Pointer(&client)))
				smallWindow = dashboardSidebar(int(client.Right)) == 0
				if menuOpen && !smallWindow {
					menuOpen = false
					scrollY = 0
					buildPage()
				} else {
					syncViewport()
				}
			}
			setHomePreviewVisible(pageIndex == 0 && !menuOpen && wp != 1 && !forwarding.snapshot().running)
			if wp == 1 {
				renderer.close()
				clockPreview = homePreviewPacket{}
				releaseGallery()
			} else if pageIndex == dashboardDevicePage && clockPreview.Model == "" {
				mu.Lock()
				st := state
				mu.Unlock()
				clockPreview, clockPreviewError = deviceClockSample(st)
			} else if pageIndex == 1 {
				if wallpaperView && len(gallery.options) == 0 && galleryCancel == nil {
					loadGallery(true)
				} else if !wallpaperView && clockPreview.Model == "" {
					updateClockSample(0)
				}
			}
			return 0
		case 0x113:
			minimized, _, _ := user32.NewProc("IsIconic").Call(wnd)
			if minimized != 0 || menuOpen {
				return 0
			}
			if isAddonPage() && addonPreview && !demoTimerEnd.IsZero() {
				if !demoTimerEnd.After(time.Now()) {
					demoTimerEnd = time.Time{}
					addonNote = "Preview countdown ended"
				}
				invalidate()
			} else if pageIndex == 0 {
				setHomePreviewVisible(!forwarding.snapshot().running)
				timerTicks++
				if timerTicks%3 == 0 {
					refresh()
				} else if !forwarding.snapshot().running {
					invalidate()
				}
			} else if pageIndex == dashboardScreenPage && forwarding.snapshot() != lastForwardingState {
				updateForwardingButtons()
				invalidate()
			} else if pageIndex == 2 && experimentalWinUSB(c) {
				invalidate()
			} else if pageIndex == 4 {
				timerTicks++
				if timerTicks%3 == 0 {
					invalidate()
				}
			}
			return 0
		case 0x8006:
			invalidate()
			return 0
		case 0x8002:
			mu.Lock()
			loaded := appsLoaded
			appsChanged := appsRevision != displayedAppsRevision
			places, searchComplete := placeResults, placeSearchComplete
			foundHub, originalHub := discoveredHub, discoveryOriginal
			placeResults, placeSearchComplete = nil, false
			discoveredHub, discoveryOriginal = "", ""
			mu.Unlock()
			if !menuOpen && ((pageIndex == dashboardAppsPage || pageIndex == dashboardEnabledPage) && appsChanged || waitingForApps && loaded) {
				buildPage()
				return 0
			}
			if foundHub != "" && pageIndex == 2 && strings.TrimSpace(get(230)) == originalHub {
				user32.NewProc("SetWindowTextW").Call(fields[230], uintptr(unsafe.Pointer(wide(foundHub))))
			}
			if searchComplete && pageIndex == 3 {
				displayedPlaces = places
				list := fields[2480]
				user32.NewProc("SendMessageW").Call(list, 0x14b, 0, 0)
				user32.NewProc("SendMessageW").Call(list, 0x143, 0, uintptr(unsafe.Pointer(wide("Choose a matching place"))))
				for _, place := range places {
					user32.NewProc("SendMessageW").Call(list, 0x143, 0, uintptr(unsafe.Pointer(wide(place.label()))))
				}
				user32.NewProc("SendMessageW").Call(list, 0x14e, 0, 0)
			}
			invalidate()
			return 0
		case wmAddonAction:
			mu.Lock()
			result := addonResponse
			mu.Unlock()
			addonPending = false
			if !menuOpen && isAddonPage() {
				addonNote = result.message
				if result.changed {
					buildPage()
				} else {
					invalidate()
				}
				if result.replace != nil && confirmAddon("Replace the running countdown?", result.message+". Starting this one replaces it.") {
					performAddon(*result.replace, result.done)
				}
			}
			return 0
		case wmWallpaperPreview:
			mu.Lock()
			result := galleryResult
			galleryResult = nil
			mu.Unlock()
			if result == nil || result.generation != galleryGeneration || pageIndex != 1 || !wallpaperView {
				return 0
			}
			galleryCancel()
			galleryCancel = nil
			gallery, galleryFrame, galleryNote = result.gallery, result.frame, result.problem
			if len(galleryFrame) > 0 {
				mu.Lock()
				st := state
				mu.Unlock()
				if sample, e := deviceClockSample(st); e == "" {
					sample.Wallpaper = previewWallpaper(galleryFrame, effectiveWallpaperDim(gallery.settings, time.Now()))
					sample.WallpaperHash = assetHash(sample.Wallpaper)
					clockPreview = sample
				}
			}
			if result.loaded {
				list := fields[2201]
				user32.NewProc("SendMessageW").Call(list, 0x14b, 0, 0)
				for _, choice := range gallery.options {
					user32.NewProc("SendMessageW").Call(list, 0x143, 0, uintptr(unsafe.Pointer(wide(choice.label))))
				}
				user32.NewProc("SendMessageW").Call(list, 0x14e, uintptr(gallery.selected), 0)
				var enabled uintptr
				if len(gallery.options) != 0 {
					enabled = 1
				}
				user32.NewProc("EnableWindow").Call(fields[2202], enabled)
			}
			invalidate()
			return 0
		case 0x2c:
			// The system keeps ownership of keyboard selection and the drop-down.
			measure := (*struct{ Type, ID, Item, Width, Height uint32 })(comPointer(lp))
			if measure.Type == 3 {
				measure.Height = 26
				return 1
			}
			return 0
		case 0x2b:
			item := (*winDrawItem)(comPointer(lp))
			if item.Type == 3 {
				r := item.Rect
				fill, ink := inputBrush, foreground
				if item.State&1 != 0 {
					fill = primaryBrush
				}
				if item.State&4 != 0 {
					ink = muted
				}
				user32.NewProc("FillRect").Call(item.DC, uintptr(unsafe.Pointer(&r)), fill)
				oldFont, _, _ := gdi32.NewProc("SelectObject").Call(item.DC, normal)
				defer gdi32.NewProc("SelectObject").Call(item.DC, oldFont)
				text := ""
				if item.Item != ^uint32(0) {
					length, _, _ := user32.NewProc("SendMessageW").Call(item.Window, 0x149, uintptr(item.Item), 0)
					if length < 4096 {
						buf := make([]uint16, length+1)
						user32.NewProc("SendMessageW").Call(item.Window, 0x148, uintptr(item.Item), uintptr(unsafe.Pointer(&buf[0])))
						text = syscall.UTF16ToString(buf)
					}
				}
				gdi32.NewProc("SetBkMode").Call(item.DC, 1)
				gdi32.NewProc("SetTextColor").Call(item.DC, ink)
				r.Left += 8
				r.Right -= 6
				user32.NewProc("DrawTextW").Call(item.DC, uintptr(unsafe.Pointer(wide(text))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x8824)
				if item.State&0x10 != 0 {
					user32.NewProc("DrawFocusRect").Call(item.DC, uintptr(unsafe.Pointer(&r)))
				}
				return 1
			}
			if item.Type != 4 {
				return 0
			}
			dc := item.DC
			r := item.Rect
			if toggle, ok := toggles[int(item.ID)]; ok {
				user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), cardBrush)
				track := raisedBrush
				knobX := r.Right - 37
				if toggle.on {
					track = highlightBrush
					knobX += 17
				}
				oldBrush, _, _ := gdi32.NewProc("SelectObject").Call(dc, track)
				pen := borderPen
				if toggle.on {
					pen = accentPen
				}
				oldPen, _, _ := gdi32.NewProc("SelectObject").Call(dc, pen)
				y := (r.Top+r.Bottom)/2 - 10
				gdi32.NewProc("RoundRect").Call(dc, uintptr(r.Right-41), uintptr(y), uintptr(r.Right-3), uintptr(y+20), 20, 20)
				white, _, _ := gdi32.NewProc("GetStockObject").Call(0)
				gdi32.NewProc("SelectObject").Call(dc, white)
				gdi32.NewProc("Ellipse").Call(dc, uintptr(knobX), uintptr(y+3), uintptr(knobX+14), uintptr(y+17))
				gdi32.NewProc("SelectObject").Call(dc, oldBrush)
				gdi32.NewProc("SelectObject").Call(dc, oldPen)
				oldFont, _, _ := gdi32.NewProc("SelectObject").Call(dc, normal)
				gdi32.NewProc("SetBkMode").Call(dc, 1)
				gdi32.NewProc("SetTextColor").Call(dc, foreground)
				r.Left += 3
				r.Right -= 49
				user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(toggle.label))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x824)
				if item.State&0x10 != 0 {
					user32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&r)))
				}
				gdi32.NewProc("SelectObject").Call(dc, oldFont)
				return 1
			}
			activeProfile := selectedProfile
			activeNav := item.ID == uint32(100+dashboardNavIndex(pageIndex)) && !menuOpen
			activeTab := item.ID == uint32(3000+pageIndex) && !wallpaperView || item.ID == 3025 && wallpaperView
			activeSection := pageIndex == 1 && (item.ID == 2213 && !settingsSample || item.ID == 2214 && settingsSample) || pageIndex == 4 && item.ID == uint32(3320+noticeSection)
			isPrimary := item.ID == 4540 || item.ID == 4541 || item.ID == 4545 || item.ID == 4548 || item.ID == 4510 || item.ID == 3316 || item.ID == 2202 || item.ID == 3001 && pageIndex == 0 || item.ID == 211 || item.ID == 227 || item.ID == 235 || item.ID == 247 || item.ID == 253 || item.ID == 271 || item.ID == 3315 || item.ID == 3337 || item.ID == 3338 || item.ID == 4034 || item.ID == 4054
			isProfileActive := (item.ID == 201 && activeProfile == "minimal") || (item.ID == 202 && activeProfile == "desk") || (item.ID == 203 && activeProfile == "bedside")
			fill := raisedBrush
			if activeNav || activeTab || activeSection || isProfileActive || item.State&1 != 0 {
				fill = primaryBrush
			}
			if isPrimary && item.State&4 == 0 {
				fill = highlightBrush
			}
			pen := borderPen
			if activeNav || activeTab || activeSection || isProfileActive || item.State&1 != 0 {
				pen = accentPen
			}
			outer := brush
			appAction := (pageIndex == dashboardAppsPage || pageIndex == dashboardEnabledPage) &&
				item.ID >= 3000 && item.ID <= 3025 && item.ID != 3000+dashboardAppsPage && item.ID != 3000+dashboardEnabledPage
			if item.ID == dashboardBackID || menuOpen {
				outer = brush
			} else if item.ID >= 100 && item.ID < uint32(100+len(dashboardNav)) || pageIndex == 0 || appAction {
				outer = cardBrush
			} else if (item.ID < 3000 || item.ID > 3025) && (item.ID < 4501 || item.ID > 4503) {
				outer = cardBrush
			}
			oldBrush, _, _ := gdi32.NewProc("SelectObject").Call(dc, fill)
			oldPen, _, _ := gdi32.NewProc("SelectObject").Call(dc, pen)
			user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), outer)
			gdi32.NewProc("RoundRect").Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), 14, 14)
			gdi32.NewProc("SelectObject").Call(dc, oldBrush)
			gdi32.NewProc("SelectObject").Call(dc, oldPen)
			oldFont, _, _ := gdi32.NewProc("SelectObject").Call(dc, normal)
			if item.ID >= 100 && item.ID < uint32(100+len(dashboardNav)) {
				gdi32.NewProc("SelectObject").Call(dc, navFont)
			}
			gdi32.NewProc("SetBkMode").Call(dc, 1)
			col := foreground
			if activeNav || activeTab || activeSection || isProfileActive || item.State&1 != 0 {
				col = accent
			}
			if isPrimary && item.State&4 == 0 {
				col = bg
			}
			if item.State&4 != 0 {
				col = muted
			}
			gdi32.NewProc("SetTextColor").Call(dc, col)
			buf := make([]uint16, 128)
			user32.NewProc("GetWindowTextW").Call(item.Window, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			textRect := r
			textStyle := uintptr(0x825)
			if item.ID >= 100 && item.ID < uint32(100+len(dashboardNav)) {
				drawDashboardIcon(dc, iconPen, dashboardNav[item.ID-100].icon, int(r.Left)+10, int(r.Top+r.Bottom)/2-9, 1)
				textRect.Left += 35
				textRect.Right -= 5
				textStyle = 0x824
			}
			user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(&buf[0])), ^uintptr(0), uintptr(unsafe.Pointer(&textRect)), textStyle)
			if item.State&0x10 != 0 {
				r.Left += 4
				r.Top += 4
				r.Right -= 4
				r.Bottom -= 4
				user32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&r)))
			}
			gdi32.NewProc("SelectObject").Call(dc, oldFont)
			return 1
		case 0x135, 0x138:
			if editChrome[lp] {
				gdi32.NewProc("SetTextColor").Call(wp, muted)
				gdi32.NewProc("SetBkColor").Call(wp, inputBg)
				return inputBrush
			}
			gdi32.NewProc("SetTextColor").Call(wp, foreground)
			gdi32.NewProc("SetBkMode").Call(wp, 1)
			gdi32.NewProc("SetBkColor").Call(wp, surface)
			return cardBrush
		case 0x133, 0x134:
			col := foreground
			if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(lp); enabled == 0 {
				col = muted
			}
			gdi32.NewProc("SetTextColor").Call(wp, col)
			gdi32.NewProc("SetBkColor").Call(wp, inputBg)
			return inputBrush
		case 0x14:
			return 1
		case 0xf:
			var ps winPaint
			dc, _, _ := user32.NewProc("BeginPaint").Call(wnd, uintptr(unsafe.Pointer(&ps)))
			var client winRect
			user32.NewProc("GetClientRect").Call(wnd, uintptr(unsafe.Pointer(&client)))
			// Present a completed paint in one blit. Child controls are clipped
			// by WS_CLIPCHILDREN on the destination DC.
			dest := dc
			defer user32.NewProc("EndPaint").Call(wnd, uintptr(unsafe.Pointer(&ps)))
			if client.Right <= 0 || client.Bottom <= 0 {
				return 0
			}
			if mem, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(dest); mem != 0 {
				defer gdi32.NewProc("DeleteDC").Call(mem)
				if bmp, _, _ := gdi32.NewProc("CreateCompatibleBitmap").Call(dest, uintptr(client.Right), uintptr(client.Bottom)); bmp != 0 {
					defer gdi32.NewProc("DeleteObject").Call(bmp)
					old, _, _ := gdi32.NewProc("SelectObject").Call(mem, bmp)
					defer gdi32.NewProc("SelectObject").Call(mem, old)
					dc = mem
					defer gdi32.NewProc("BitBlt").Call(dest, 0, 0, uintptr(client.Right), uintptr(client.Bottom), mem, 0, 0, 0xcc0020)
				}
			}
			user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&client)), brush)
			clientWidth, clientHeight := dashboardWorkspaceWidth(int(client.Right)), max(pageHeight(), int(client.Bottom))
			sidebarWidth := dashboardSidebar(int(client.Right))
			var oldOrigin winPoint
			gdi32.NewProc("SetViewportOrgEx").Call(dc, 0, uintptr(-scrollY), uintptr(unsafe.Pointer(&oldOrigin)))
			defer gdi32.NewProc("SetViewportOrgEx").Call(dc, uintptr(oldOrigin.X), uintptr(oldOrigin.Y), 0)
			sidebar := winRect{0, 0, int32(sidebarWidth), int32(clientHeight)}
			user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&sidebar)), cardBrush)
			draw := func(s string, x, y, w, h int, f, col uintptr) {
				old, _, _ := gdi32.NewProc("SelectObject").Call(dc, f)
				gdi32.NewProc("SetTextColor").Call(dc, col)
				gdi32.NewProc("SetBkMode").Call(dc, 1)
				r := winRect{int32(x + sidebarWidth), int32(y), int32(x + w + sidebarWidth), int32(y + h)}
				user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x800|0x20|0x10)
				gdi32.NewProc("SelectObject").Call(dc, old)
			}
			card := func(x, y, w, h int) {
				old, _, _ := gdi32.NewProc("SelectObject").Call(dc, cardBrush)
				oldPen, _, _ := gdi32.NewProc("SelectObject").Call(dc, borderPen)
				gdi32.NewProc("RoundRect").Call(dc, uintptr(x+sidebarWidth), uintptr(y), uintptr(x+w+sidebarWidth), uintptr(y+h), 18, 18)
				gdi32.NewProc("SelectObject").Call(dc, old)
				gdi32.NewProc("SelectObject").Call(dc, oldPen)
			}
			if menuOpen {
				user32.NewProc("DrawIconEx").Call(dc, 16, 16, brandIcon, 34, 34, 0, 0, 3)
				draw("FractureOS", 60, 11, clientWidth-76, 36, titleFont, foreground)
				draw("What do you want to do?", 17, 52, clientWidth-34, 24, normal, muted)
				for i, label := range []string{"TOMTOM", "FROM THIS PC", "SETUP"} {
					draw(label, 17, 79+i*87, clientWidth-34, 23, navFont, accent)
				}
				return 0
			}
			if sidebarWidth != 0 {
				user32.NewProc("DrawIconEx").Call(dc, 16, 25, brandIcon, 30, 30, 0, 0, 3)
				draw("FractureOS", 54-sidebarWidth, 22, 100, 36, normal, foreground)
				draw("v"+version, 16-sidebarWidth, 62, sidebarWidth-20, 24, navFont, muted)
				draw("TOMTOM", 20-sidebarWidth, 87, 150, 22, navFont, muted)
				draw("FROM THIS PC", 20-sidebarWidth, 260, 150, 22, navFont, muted)
				draw("SETUP", 20-sidebarWidth, 433, 150, 22, navFont, muted)
			}
			destination := dashboardNav[dashboardNavIndex(pageIndex)]
			if pageIndex == dashboardDeveloperPage {
				destination.title, destination.hint = "Developer settings", "Choose how much detail the Windows app shows."
			}
			if isAddonPage() {
				destination.title, destination.hint = "Add-ons", "Install tools and palettes for your TomTom."
				if addonPreview {
					destination.title, destination.hint = "Add-ons preview", "Try the controls with a temporary library and simulated TomTom."
				}
			}
			if destination.page == dashboardAppsPage {
				for _, app := range dashboardApps {
					if app.page == pageIndex {
						destination.title = app.name
						destination.hint = app.hint
					}
				}
			}
			var contentDC uintptr
			if sidebarWidth == 0 {
				// Draw the title in the fixed toolbar and clip painting below it.
				draw(destination.title, 167, scrollY+8, clientWidth-179, 38, sectionFont, foreground)
				contentDC, _, _ = gdi32.NewProc("SaveDC").Call(dc)
				if contentDC != 0 {
					gdi32.NewProc("IntersectClipRect").Call(dc, 0, uintptr(scrollY+dashboardHeaderHeight), uintptr(client.Right), uintptr(scrollY+int(client.Bottom)))
					defer gdi32.NewProc("RestoreDC").Call(dc, contentDC)
				}
			} else {
				draw(destination.title, 25, 16, clientWidth-55, 40, titleFont, foreground)
			}
			draw(destination.hint, 26, 57, clientWidth-55, 22, normal, muted)
			mu.Lock()
			st := state
			note := message
			appSettings, loaded := integrations, appsLoaded
			last := lastSuccess
			mu.Unlock()
			switch pageIndex {
			case 0:
				leftCard, rightCard := dashboardCardBounds(clientWidth)
				bottomRightCard := dashboardRightBottomCardBounds(clientWidth)
				card(leftCard.x, leftCard.y, leftCard.width, leftCard.height)
				card(rightCard.x, rightCard.y, rightCard.width, rightCard.height)
				card(bottomRightCard.x, bottomRightCard.y, bottomRightCard.width, bottomRightCard.height)
				mirrorCard := dashboardFullCardBounds(clientWidth, 557, 61)
				card(mirrorCard.x, mirrorCard.y, mirrorCard.width, mirrorCard.height)
				sharing := forwarding.snapshot().message
				if sharing == "" {
					sharing = "No active screen share"
				}
				mirrorLabel := dashboardControlBounds(48, 572, 790, 36, clientWidth)
				if c.DeveloperMode {
					mirrorLabel = dashboardControlBounds(266, 572, 585, 36, clientWidth)
				}
				draw(sharing, mirrorLabel.x, mirrorLabel.y, mirrorLabel.width, mirrorLabel.height, navFont, muted)
				mu.Lock()
				packet := preview
				mu.Unlock()
				previewWidth := min(320, leftCard.width-24)
				previewX := leftCard.x + (leftCard.width-previewWidth)/2
				sample := packet.Model == "" && clockPreview.Model != ""
				if sample {
					packet = clockPreview
				}
				if forwarding.snapshot().running {
					draw("Home preview paused while sharing the PC screen.", leftCard.x+20, 210, leftCard.width-40, 100, normal, muted)
				} else if e := renderer.drawSized(dc, previewX+sidebarWidth, 142, previewWidth, previewWidth*3/4, packet); e != nil {
					draw(e.Error(), leftCard.x+20, 210, leftCard.width-40, 100, normal, muted)
				}
				summary := "Live home preview · rendered on this PC"
				if packet.Model == "" {
					summary = "Waiting for your TomTom"
				}
				if forwarding.snapshot().running {
					summary = "PC screen sharing"
				} else if last.IsZero() || time.Since(last) > 10*time.Second {
					summary = "TomTom offline"
					if sample {
						summary += " · sample clock"
					} else if packet.Model != "" {
						summary += " · last home preview"
					}
				}
				draw(summary, leftCard.x+18, 394, leftCard.width-36, 24, navFont, muted)
				contentX := rightCard.x + 22
				contentWidth := rightCard.width - 44
				draw("Quick actions", contentX, 148, contentWidth, 32, sectionFont, foreground)
				status := "Open Connection to set up your TomTom."
				if !last.IsZero() && time.Since(last) < 10*time.Second {
					status = "Connected through your hub"
					if effectiveConnectionMode(c) == "direct" {
						status = "Connected by USB"
					}
					if st.WeatherLive {
						status += fmt.Sprintf("  ·  %.1f °C", float64(st.Temperature)/10)
					}
				}
				draw(status, contentX, 313, contentWidth, 32, navFont, accent)
				draw("Timer in minutes", bottomRightCard.x+22, bottomRightCard.y+16, bottomRightCard.width-44, 30, sectionFont, foreground)
				timerText := "No active countdown"
				if st.Timer > 0 {
					timerText = fmt.Sprintf("Remaining: %d:%02d", st.Timer/60, st.Timer%60)
				}
				draw(timerText, bottomRightCard.x+22, bottomRightCard.y+54, bottomRightCard.width-44, 28, normal, accent)
			case 1:
				left := dashboardControlBounds(25, 126, 475, 435, clientWidth)
				right := dashboardControlBounds(512, 126, 369, 435, clientWidth)
				card(left.x, left.y, left.width, left.height)
				card(right.x, right.y, right.width, right.height)
				if !wallpaperView {
					c3 := dashboardFullCardBounds(clientWidth, 568, 51)
					card(c3.x, c3.y, c3.width, c3.height)
				}
				previewWidth := min(320, right.width-32)
				previewHeight := previewWidth * 3 / 4
				x := right.x + (right.width-previewWidth)/2
				y := right.y + 67
				if wallpaperView {
					draw("Wallpaper preview", right.x+16, right.y+18, right.width-32, 34, sectionFont, foreground)
					if len(galleryFrame) > 0 {
						if clockPreview.Model == "" || renderer.drawSized(dc, x+sidebarWidth, y, previewWidth, previewHeight, clockPreview) != nil {
							drawBGRA(dc, x+sidebarWidth, y, previewWidth, previewHeight, galleryFrame)
						}
					} else {
						draw(galleryNote, right.x+16, y+30, right.width-32, 65, normal, muted)
					}
					if len(gallery.options) != 0 {
						draw(fmt.Sprintf("%s   ·   %d/%d", gallery.options[gallery.selected].label, gallery.selected+1, len(gallery.options)),
							right.x+16, y+previewHeight+12, right.width-32, 36, normal, foreground)
					}
				} else {
					heading := "Clock preview"
					if settingsSample {
						heading = "Settings preview"
					}
					draw(heading, right.x+16, right.y+18, right.width-32, 34, sectionFont, foreground)
					if clockPreview.Model != "" {
						if err := renderer.drawSized(dc, x+sidebarWidth, y, previewWidth, previewHeight, clockPreview); err != nil {
							draw(err.Error(), right.x+16, y+30, right.width-32, 65, normal, muted)
						}
					} else {
						draw(clockPreviewError, right.x+16, y+30, right.width-32, 65, normal, muted)
					}
					draw(previewHint, right.x+16, y+previewHeight+12, right.width-32, 36, navFont, muted)
				}
			case dashboardDeveloperPage:
				box := dashboardFullCardBounds(clientWidth, 126, pageHeight()-208)
				card(box.x, box.y, box.width, box.height)
			case 2:
				mode, _, pairing, trial := connectionBasics()
				bounds := dashboardFullCardBounds(clientWidth, 126, pageHeight()-208)
				card(bounds.x, bounds.y, bounds.width, bounds.height)
				hint := func(text string, x, y, w int) {
					b := dashboardControlBounds(x, y, w, 25, clientWidth)
					draw(text, b.x, b.y, b.width, 25, normal, muted)
				}
				switch mode {
				case 0:
					hint("Plug your TomTom into this PC by USB.", 48, 238, 810)
					if c.DeveloperMode {
						hint("TomTom USB address", 48, 273, 380)
					}
				case 2:
					if trial {
						hint("Use the VID and PID from the timed TomTom USB trial.", 48, 227, 790)
						hint("Vendor ID", 48, 254, 175)
						hint("Product ID", 240, 254, 175)
						hint("Windows loads its built-in WinUSB driver for the trial gadget.", 48, 326, 790)
					}
					if status, ok := winUSBConnectionStatus.Load().(string); experimentalWinUSB(c) && ok && status != "" {
						y := 239
						if trial {
							y = 365
						}
						hint(status, 48, y, 790)
					}
				default:
					hint("Hub address", 48, 234, 380)
					if pairing {
						hint("Certificate fingerprint (SHA-256)", 48, 334, 385)
						hint("Access token (blank keeps saved token)", 456, 334, 399)
					}
				}
			case dashboardAddonsPage, dashboardInstalledAddonsPage, dashboardAddonSettingsPage:
				line := func(text string, y int, font, ink uintptr) {
					draw(text, 42, y, clientWidth-84, 25, font, ink)
				}
				switch {
				case addonProblem != "":
					line("Could not load the library. "+addonProblem, 147, normal, muted)
				case pageIndex == dashboardAddonsPage:
					for i, pkg := range bundledAddons {
						y := 194 + i*140
						card(26, y, clientWidth-52, 136)
						line(pkg.Name, y+9, sectionFont, foreground)
						line(pkg.Description, y+40, normal, muted)
						kind := "Tool"
						if pkg.Kind == addonTheme {
							kind = "Appearance"
						}
						line(kind+"  ·  TomTom  ·  Bundled", y+67, navFont, accent)
					}
				case addonSelected == "" || len(addonState) == 0:
					line("No add-ons installed", 150, sectionFont, foreground)
				default:
					item := addonState[addonSelected]
					pkg := item.Package
					height := 158
					if pageIndex == dashboardAddonSettingsPage {
						height = 296
					}
					card(26, 186, clientWidth-52, height)
					line(pkg.Name, 197, sectionFont, foreground)
					line(pkg.Description, 227, normal, muted)
					enabled := "Disabled"
					if item.Enabled {
						enabled = "Enabled"
					}
					line(enabled+"  ·  "+pkg.Author+"  ·  "+pkg.Version, 254, navFont, accent)
					if pageIndex == dashboardAddonSettingsPage {
						if pkg.Kind == addonTimer {
							line("Starting or cancelling affects the TomTom’s shared countdown.", 399, navFont, muted)
						} else {
							line("Palette: "+pkg.Palette, 279, normal, muted)
							line("The device keeps the applied palette until you change it.", 355, navFont, muted)
						}
					}
				}
				if addonPreview {
					var demoStatus []string
					if remaining := int(time.Until(demoTimerEnd) / time.Second); !demoTimerEnd.IsZero() && remaining >= 0 {
						demoStatus = append(demoStatus, fmt.Sprintf("Countdown %d:%02d", remaining/60, remaining%60))
					}
					if demoPalette != "" {
						demoStatus = append(demoStatus, "Palette "+demoPalette)
					}
					if len(demoStatus) > 0 {
						line(strings.Join(demoStatus, "  ·  "), 485, navFont, accent)
					}
				}
				note = addonNote

			case dashboardAppsPage, dashboardEnabledPage:
				if len(visibleApps) == 0 {
					draw("No enabled apps to show", 25, 189, clientWidth-50, 40, sectionFont, foreground)
					draw("Open All apps to choose one, or refresh after connecting your hub.", 25, 238, clientWidth-50, 35, normal, muted)
				}
				for i, app := range visibleApps {
					tile := appTile(i, c.DeveloperMode)
					b := dashboardControlBounds(tile.x, tile.y, tile.width, tile.height, clientWidth)
					card(b.x, b.y, b.width, b.height)
					statusY := b.y + 76
					if c.DeveloperMode {
						drawAppBadge(dc, app, sidebarWidth+b.x+22, b.y+22)
						draw(app.name, b.x+99, b.y+22, b.width-114, 31, sectionFont, foreground)
						draw("Built in", b.x+100, b.y+54, b.width-119, 24, navFont, uintptr(app.colour))
						draw(app.description, b.x+23, b.y+98, b.width-40, 29, normal, foreground)
						statusY = b.y + 150
					} else {
						drawDashboardIcon(dc, iconPen, app.icon, sidebarWidth+b.x+12, b.y+17, 1)
						draw(app.name, b.x+39, b.y+11, b.width-49, 30, sectionFont, foreground)
						draw(app.description, b.x+13, b.y+45, b.width-26, 25, navFont, muted)
					}
					status := app.status(c, appSettings, loaded)
					ink := muted
					if status == "Enabled" {
						ink = color(98, 226, 165)
					}
					actionX := dashboardControlBounds(tile.x+tile.width-158, 0, 133, 0, clientWidth).x
					draw("●  "+status, b.x+13, statusY, actionX-b.x-20, 27, navFont, ink)
				}
			case dashboardMediaPage, dashboardSensorsPage, dashboardAgendaPage:
				left, right := dashboardCardBounds(clientWidth)
				height := min(424, pageHeight()-178)
				card(left.x, left.y, left.width, height)
				card(right.x, right.y, right.width, height)
				x, w := right.x+23, right.width-41
				title := func(s string) { draw(s, left.x+23, 150, left.width-44, 34, sectionFont, foreground) }
				side := func(s string) { draw(s, x, 150, w, 34, sectionFont, foreground) }
				help := func(s string, y int) { draw(s, x, y, w, 26, navFont, muted) }
				switch pageIndex {
				case dashboardMediaPage:
					title("Playback")
					side("Music on your TomTom")
					help("Open Spotify on this PC, then use Music", 208)
					help("on your TomTom to control playback.", 235)
					if loaded {
						help("Lyrics load when you open the lyrics page.", 286)
					} else {
						help("Connect and refresh Apps to edit lyrics.", 286)
					}
					help("For sound through the TomTom speaker,", 326)
					help("choose your playback device in Audio.", 353)
				case dashboardSensorsPage:
					title("Desk mode")
					if c.DeveloperMode {
						side("First-time setup")
						help("Windows may ask you for permission.", 388)
						help("Return here to check the sensor.", 415)
					} else {
						side("Sensor setup")
						help("Open Developer settings for sensor tools.", 207)
					}
					draw("Use Desk mode with PC data turned on.", left.x+24, 260, left.width-45, 26, navFont, muted)
				case dashboardAgendaPage:
					title("Calendar")
					side("What to show")
					help("Use 0 for no reminders, or up to 60.", 391)
					if !loaded || appSettings.Agenda == nil {
						draw("Connect a compatible hub to save.", left.x+24, 406, left.width-45, 26, navFont, muted)
					}
				}
			case 3:
				bounds := dashboardFullCardBounds(clientWidth, 126, min(433, pageHeight()-170))
				card(bounds.x, bounds.y, bounds.width, bounds.height)
				if c.DeveloperMode {
					for i, name := range []string{"Latitude", "Longitude", "Hot (°C)", "Cold (°C)", "Gusts (km/h)"} {
						b := dashboardControlBounds(48+163*i, 348, 154, 24, clientWidth)
						draw(name, b.x, b.y, b.width, 24, normal, muted)
					}
				} else {
					if !loaded {
						draw("Reconnect to load your forecast settings.", 46, 317, clientWidth-88, 28, navFont, muted)
					} else {
						draw("Choose a result to change your saved location.", 46, 317, clientWidth-88, 28, navFont, muted)
					}
				}
			case 4:
				left, right := dashboardCardBounds(clientWidth)
				card(left.x, left.y, left.width, 400)
				card(right.x, right.y, right.width, 400)
				noteText := func(text string, y, width int, f, col uintptr) {
					bounds := dashboardControlBounds(483, y, width, 24, clientWidth)
					draw(text, bounds.x, y, bounds.width, 24, f, col)
				}
				headings := [4]string{"App filters", "Quiet hours · Windows PC", "TomTom display", "Windows access"}
				heading := headings[noticeSection]
				if noticeEditor == 284 {
					heading = "Edit allowed apps"
				}
				if noticeEditor == 251 {
					heading = "Edit blocked apps"
				}
				noteText(heading, 142, 365, sectionFont, foreground)
				switch {
				case noticeEditor != 0:
					noteText("One app name or Windows app ID per line", 177, 365, navFont, muted)
				case noticeSection == 0:
					noteText("Allowed apps", 222, 265, normal, foreground)
					noteText(notificationListSummary(get(284)), 256, 265, navFont, muted)
					noteText("Blocked apps", 303, 265, normal, foreground)
					noteText(notificationListSummary(get(251)), 337, 265, navFont, muted)
				case noticeSection == 1:
					col := muted
					if checked(281) {
						col = foreground
					}
					noteText("Starts", 215, 156, normal, col)
					bounds := dashboardControlBounds(657, 215, 160, 24, clientWidth)
					draw("Ends", bounds.x, 215, bounds.width, 24, normal, col)
					noteText("Windows local time · HH:MM", 291, 360, navFont, muted)
				case noticeSection == 2:
					noteText("Display duration (seconds)", 217, 360, normal, foreground)
				}
			case dashboardDevicePage:
				cardHeight := min(434, pageHeight()-168)
				left := dashboardControlBounds(25, 126, 433, cardHeight, clientWidth)
				right := dashboardControlBounds(470, 126, 411, cardHeight, clientWidth)
				card(left.x, left.y, left.width, left.height)
				card(right.x, right.y, right.width, right.height)
				draw("Clock mode preview", right.x+20, 147, right.width-35, 32, sectionFont, foreground)
				sample := clockPreview
				profile := map[string]int{"desk": 1, "bedside": 2}[selectedProfile]
				if offset, e := strconv.Atoi(get(224)); e == nil && offset >= -720 && offset <= 840 {
					sample.Model = strings.Replace(sample.Model, "\nEND\n", fmt.Sprintf("\noffset=%d\nEND\n", offset), 1)
				}
				sample.Model = strings.Replace(sample.Model, "\nEND\n", fmt.Sprintf("\nprofile=%d\ntelemetry=%d\ncpu=24\nram=53\nnet_down=360\nstats_age=0\nEND\n", profile, boolNumber(checked(225))), 1)
				sample.Received = time.Now()
				level, _ := strconv.Atoi(get(223))
				hint := "Brightness is approximate"
				if profile == 1 && checked(225) {
					hint = "Desk mode · sample PC information"
				}
				if profile == 2 {
					level = st.BedsideBrightness
					hint = "Uses the quiet hours brightness"
				}
				if level <= 0 {
					level = 100
				}
				w := min(320, right.width-32)
				hintY := 467
				if !c.DeveloperMode {
					w = min(w, 215)
					hintY = 385
				}
				if sample.Model != "" {
					if e := renderer.drawLevel(dc, sidebarWidth+right.x+(right.width-w)/2, 202, w, w*3/4, sample, level); e != nil {
						draw(e.Error(), right.x+18, 248, right.width-36, 28, navFont, muted)
					}
				} else {
					draw(clockPreviewError, right.x+18, 248, right.width-36, 28, navFont, muted)
				}
				draw(hint, right.x+18, hintY, right.width-36, 27, navFont, muted)
			case 5, dashboardQuietPage, dashboardTimersPage:
				height := 226
				if pageIndex == 5 {
					height = 346
				}
				if pageIndex == dashboardQuietPage {
					height = 340
				}
				bounds := dashboardFullCardBounds(clientWidth, 126, height)
				card(bounds.x, bounds.y, bounds.width, bounds.height)
				if pageIndex == 5 {
					tomtomVersion := st.Version
					if tomtomVersion == "" {
						tomtomVersion = "Not connected"
					}
					draw("Installed app: "+version+"  ·  TomTom: "+tomtomVersion, 42, 149, 520, 25, normal, foreground)
				}
			case dashboardExtensionPage:
				bounds := dashboardFullCardBounds(clientWidth, 126, 345)
				card(bounds.x, bounds.y, bounds.width, bounds.height)
			case dashboardScreenPage, dashboardAudioPage:
				left, right := dashboardCardBounds(clientWidth)
				height := min(429, pageHeight()-166)
				card(left.x, left.y, left.width, height)
				card(right.x, right.y, right.width, height)
				x, w := right.x+21, right.width-41
				if pageIndex == dashboardScreenPage {
					fwd := forwarding.snapshot()
					y := 413
					if c.DeveloperMode {
						y = 466
						draw(fwd.rate(), left.x+21, 500, left.width-40, 24, navFont, accent)
					}
					draw(fwd.message, left.x+21, y, left.width-40, 24, navFont, foreground)
					switch screenMode() {
					case 2:
						for i, label := range []string{"Left", "Top", "Width", "Height"} {
							b := dashboardControlBounds(48+i*94, 327, 89, 24, clientWidth)
							draw(label, b.x, b.y, b.width, b.height, navFont, muted)
						}
					case 3:
						if len(screenSources) == 0 {
							draw("Use Existing second display for the bundled driver.", left.x+21, 330, left.width-42, 25, navFont, accent)
						} else {
							draw("Choose Extend in Windows display settings.", left.x+21, 331, left.width-42, 35, navFont, muted)
						}
					case 4:
						if c.DeveloperMode {
							draw("Choose a second display, then start sharing.", left.x+21, 374, left.width-42, 25, navFont, muted)
						}
					default:
						draw("Only share content you want others to see.", left.x+21, 336, left.width-42, 26, navFont, muted)
					}
				} else {
					draw("Choose an output", x, 150, w, 33, sectionFont, foreground)
					draw("Choose the speakers or headphones", x, 200, w, 24, normal, muted)
					draw("you use to hear the app on this PC.", x, 227, w, 24, normal, muted)
					if c.DeveloperMode {
						draw("Share just one app", x, 342, w, 30, normal, foreground)
						draw("Use the mixer to send one app to a virtual", x, 378, w, 23, navFont, muted)
						draw("cable, then select that cable on the left.", x, 401, w, 23, navFont, muted)
					} else {
						draw("Use VB-CABLE to share audio from one app.", x, 347, w, 34, navFont, muted)
					}
				}
			case dashboardNewsPage:
				bounds := dashboardFullCardBounds(clientWidth, 126, 355)
				card(bounds.x, bounds.y, bounds.width, bounds.height)
				draw("Recent changes", 42, 138, clientWidth-84, 30, sectionFont, foreground)
				y := 174
				for _, entry := range releaseNotes[:2] {
					if y > 400 {
						break
					}
					draw(entry.Version+"  ·  "+entry.Status, 42, y, clientWidth-84, 26, normal, accent)
					y += 28
					for idx, change := range entry.Changes {
						if idx >= 3 || y > 410 {
							break
						}
						draw("• "+change, 54, y, clientWidth-108, 28, navFont, foreground)
						y += 26
					}
					y += 8
				}
			}
			for field := range editChrome {
				if visible, _, _ := user32.NewProc("IsWindowVisible").Call(field); visible == 0 {
					continue
				}
				raw := childBounds[field]
				box := dashboardControlBounds(raw.x, raw.y, raw.width, raw.height, clientWidth)
				x := box.x + sidebarWidth
				oldBrush, _, _ := gdi32.NewProc("SelectObject").Call(dc, inputBrush)
				oldPen, _, _ := gdi32.NewProc("SelectObject").Call(dc, borderPen)
				gdi32.NewProc("RoundRect").Call(dc, uintptr(x-2), uintptr(box.y-3), uintptr(x+box.width+2), uintptr(box.y+box.height+3), 12, 12)
				gdi32.NewProc("SelectObject").Call(dc, oldPen)
				gdi32.NewProc("SelectObject").Call(dc, oldBrush)
			}

			for _, caption := range captions {
				width := caption.width
				for _, next := range captions {
					if next.y == caption.y && next.x > caption.x {
						width = min(width, next.x-caption.x-10)
					}
				}
				y, visible := editorY(caption.y)
				if !visible {
					continue
				}
				bounds := dashboardControlBounds(caption.x, y, width, 24, clientWidth)
				draw(caption.text, bounds.x, bounds.y, bounds.width, bounds.height, normal, foreground)
			}
			if pageIndex == 4 {
				draw(notificationStatus(), 25, clientHeight-80, clientWidth-50, 26, navFont, accent)
			}
			if strings.Contains(note, "dial tcp") || strings.Contains(note, "connectex:") || strings.Contains(note, "connection refused") {
				note = "Cannot connect. Check the cable or hub address in Connection, then refresh Home."
			}
			if sampleOnly {
				note = "Preview only. Connect your TomTom and refresh Home before saving changes."
			}
			draw(note, 25, clientHeight-48, clientWidth-50, 38, normal, muted)

			return 0
		case 0x10:
			if trayContext.Err() == nil && forwarding.snapshot().running {
				policy := c.MirrorCloseAction
				if latest, err := readConfig(); err == nil {
					policy = latest.MirrorCloseAction
				}
				if policy == "" {
					choice, _, _ := user32.NewProc("MessageBoxW").Call(wnd, uintptr(unsafe.Pointer(wide("Keep sharing after closing the dashboard?\nYes keeps sharing in the tray. No stops sharing."))), uintptr(unsafe.Pointer(wide("Screen forwarding"))), 3|0x20)
					switch choice {
					case 6:
						policy = "keep"
					case 7:
						policy = "stop"
					default:
						return 0
					}
					remember, _, _ := user32.NewProc("MessageBoxW").Call(wnd, uintptr(unsafe.Pointer(wide("Remember this choice for next time?"))), uintptr(unsafe.Pointer(wide("Screen forwarding"))), 4|0x20)
					if remember == 6 {
						if _, err := updateConfig(func(conf *Config) { conf.MirrorCloseAction = policy }); err != nil {
							user32.NewProc("MessageBoxW").Call(wnd, uintptr(unsafe.Pointer(wide(err.Error()))), uintptr(unsafe.Pointer(wide("Could not save preference"))), 0x10)
						}
					}
				}
				if policy == "stop" {
					forwarding.stop()
				}
			}
			user32.NewProc("DestroyWindow").Call(wnd)
			return 0
		case 2:
			mu.Lock()
			alive = false
			mu.Unlock()
			cancel()
			user32.NewProc("KillTimer").Call(wnd, 1)
			user32.NewProc("PostQuitMessage").Call(0)
			return 0
		}
		r, _, _ := user32.NewProc("DefWindowProcW").Call(wnd, uintptr(m), wp, lp)
		return r
	}
	defer func() { dashboardWindowHandler = nil }()
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	name := wide(dashboardWindowClass)
	wc := wndclass{Proc: dashboardWindowProc, Instance: instance, Icon: brandIcon, Cursor: cursor, Background: brush, Name: name}
	if atom, _, e := user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return e
	}
	defer user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(name)), instance)
	windowWidth, windowHeight := 1140, 776
	var work winRect
	user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
	x, y := int(work.Left), int(work.Top)
	if width := int(work.Right - work.Left); width > 0 {
		windowWidth = min(windowWidth, width)
		x += (width - windowWidth) / 2
	}
	if height := int(work.Bottom - work.Top); height > 0 {
		windowHeight = min(windowHeight, height)
		y += (height - windowHeight) / 2
	}
	var e error
	hwnd, _, e = user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(wide("FractureOS — Dashboard"))), 0x02ff0000, uintptr(x), uintptr(y), uintptr(windowWidth), uintptr(windowHeight), 0, 0, instance, 0)
	if hwnd == 0 {
		return e
	}
	stopClose := context.AfterFunc(trayContext, func() { user32.NewProc("PostMessageW").Call(hwnd, 0x10, 0, 0) })
	defer stopClose()
	dwm := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if dwm.Find() == nil {
		on := int32(1)
		dwm.Call(hwnd, 20, uintptr(unsafe.Pointer(&on)), 4)
	}
	var initialClient winRect
	user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&initialClient)))
	smallWindow = dashboardSidebar(int(initialClient.Right)) == 0
	menuOpen = smallWindow
	buildPage()
	user32.NewProc("ShowWindow").Call(hwnd, 1)
	user32.NewProc("SendMessageW").Call(hwnd, 5, 0, 0)
	user32.NewProc("UpdateWindow").Call(hwnd)
	user32.NewProc("SetTimer").Call(hwnd, 1, 1000, 0)
	initialConfig := c
	async(func() (string, error) {
		var q IntegrationSettings
		var e error
		for attempt := 0; attempt < 5; attempt++ {
			initialConfig, e = readConfig()
			if e == nil {
				q, e = integrationGetContext(windowCtx, initialConfig)
			}
			if e == nil || effectiveConnectionMode(initialConfig) != "direct" {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
		if e != nil {
			return "", e
		}
		mu.Lock()
		integrations = q
		appsLoaded = true
		appsRevision++
		mu.Unlock()
		out, e := hubCallContext(windowCtx, initialConfig, "status")
		if e == nil {
			var st dashboardStatus
			e = json.Unmarshal([]byte(out), &st)
			if e == nil {
				mu.Lock()
				state = st
				lastSuccess = time.Now()
				mu.Unlock()
			}
		}
		return "Connected", e
	})
	var m msg
	for {
		r, _, e := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == -1 {
			return e
		}
		if r == 0 {
			break
		}
		if m.Message == 0x20a {
			// A wheel gesture over a closed combo should scroll, never edit a setting.
			dropped, _, _ := user32.NewProc("SendMessageW").Call(m.Wnd, 0x157, 0, 0)
			if dropped == 0 {
				wheelDelta += int(int16(m.WParam >> 16))
				if steps := wheelDelta / 120; steps != 0 {
					wheelDelta %= 120
					var client winRect
					user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client)))
					switch {
					case menuOpen, int(client.Bottom) < pageHeight(), scrollY > 0:
						scrollY -= steps * 84
						syncViewport()
					case pageIndex == 1 && !wallpaperView:
						scrollEditor(editorScroll - steps)
					}
				}
				continue
			}
		}
		handled, _, _ := user32.NewProc("IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m)))
		if handled != 0 && smallWindow && m.Message == 0x100 && m.WParam == 9 {
			focus, _, _ := user32.NewProc("GetFocus").Call()
			if _, ok := childBounds[focus]; ok && focus != fields[dashboardBackID] {
				var client, box winRect
				user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client)))
				user32.NewProc("GetWindowRect").Call(focus, uintptr(unsafe.Pointer(&box)))
				user32.NewProc("MapWindowPoints").Call(0, hwnd, uintptr(unsafe.Pointer(&box)), 2)
				top := int32(dashboardHeaderHeight)
				if menuOpen {
					top = 0
				}
				if box.Top < top {
					scrollY += int(box.Top - top)
					syncViewport()
				} else if box.Bottom > client.Bottom {
					scrollY += int(box.Bottom - client.Bottom)
					syncViewport()
				}
			}
		}
		if handled == 0 {
			user32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	return nil
}
