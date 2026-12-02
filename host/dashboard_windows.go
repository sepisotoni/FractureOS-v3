package main

// Native Win32/GDI dashboard. The tray starts the window on demand and the
// window thread releases its controls and renderer on close.
import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var gdi32 = syscall.NewLazyDLL("gdi32.dll")

const wmWallpaperPreview = 0x8005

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
	Profile            string `json:"profile"`
	Face               string `json:"face"`
	Theme              string `json:"theme"`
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
	bg := color(9, 13, 20)
	surface := color(20, 28, 40)
	raised := color(29, 40, 56)
	cyan := color(55, 190, 226)
	cyanBrush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(cyan)
	defer gdi32.NewProc("DeleteObject").Call(cyanBrush)
	inputBg := color(14, 20, 30)
	primaryBg := color(23, 56, 78)
	borderCol := color(48, 64, 86)
	foreground := color(235, 242, 250)
	muted := color(152, 171, 191)
	accent := color(98, 209, 248)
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
	childBounds := map[uintptr]dashboardBounds{}
	editChrome := map[uintptr]bool{}
	var captions []dashboardCaption
	fields := map[int]uintptr{}
	pageIndex := 0
	noticeSection, noticeEditor := 0, 0
	var screenSources []windowsMirrorSource
	var audioOutputs []windowsAudioOutput
	var renderer homeRenderer
	defer renderer.close()
	var preview, clockPreview homePreviewPacket
	var clockPreviewError string
	var wallpaperView bool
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
	timerTicks := 0
	c, err := readConfig()
	if err != nil {
		return err
	}
	integrations := IntegrationSettings{Weather: defaultWeather()}
	var state dashboardStatus
	var mu sync.Mutex
	busy := false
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
		wantPreview := previewVisible
		generation := previewGeneration
		previous := preview
		previewRequestContext := previewCtx
		mu.Unlock()
		async(func() (string, error) {
			conf, e := readConfig()
			if e != nil {
				return "", e
			}
			out, e := hubCallContext(windowCtx, conf, "status")
			if e != nil {
				return "", e
			}
			var next dashboardStatus
			if e = json.Unmarshal([]byte(out), &next); e != nil {
				return "", e
			}
			var packet homePreviewPacket
			if wantPreview {
				packet, e = fetchHomePreviewContext(previewRequestContext, conf, previous)
			}
			mu.Lock()
			if wantPreview && previewVisible && generation == previewGeneration && e == nil {
				preview = packet
			}
			state = next
			lastSuccess = time.Now()
			mu.Unlock()
			if e != nil && previewRequestContext.Err() == nil {
				return "", e
			}
			return "Connected to FractureOS " + next.Version, nil
		})
	}
	control := func(class, label string, id, x, y, w, h int, style uintptr) uintptr {
		if class == "EDIT" {
			style &^= 0x800000
		}
		v, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(label))), 0x54000000|style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), hwnd, uintptr(id), instance, 0)
		controlFont := normal
		if id >= 100 && id <= 105 {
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
	layoutChildren := func(clientWidth int) {
		for i, v := range children {
			bounds := childBounds[v]
			if i < 6 {
				bounds = dashboardTabBounds(i, clientWidth)
			} else {
				bounds = dashboardControlBounds(bounds.x, bounds.y, bounds.width, bounds.height, dashboardWorkspaceWidth(clientWidth))
				bounds.x += dashboardSidebarWidth
			}
			user32.NewProc("MoveWindow").Call(v, uintptr(bounds.x), uintptr(bounds.y), uintptr(bounds.width), uintptr(bounds.height), 1)
		}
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
	updateClockSample := func() {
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
		packet, err := nativeClockSample(choice)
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
	sectionTabs := func() {
		type tab struct {
			label string
			page  int
		}
		var tabs []tab
		switch dashboardNavIndex(pageIndex) {
		case 1:
			tabs = []tab{{"General", dashboardDevicePage}, {"Quiet hours", dashboardQuietPage}, {"Timers & alarm", dashboardTimersPage}}
		case 2:
			tabs = []tab{{"Clock & faces", 1}, {"Wallpaper", 25}}
		case 3:
			tabs = []tab{{"Weather", 3}, {"Agenda", dashboardAgendaPage}, {"Notifications", 4}, {"Media & sensors", dashboardMediaPage}, {"Forwarding", dashboardAudioPage}}
		case 4:
			tabs = []tab{{"Connection", 2}, {"Updates", 5}}
		}
		for i, tab := range tabs {
			button(3000+tab.page, tab.label, 25+i*166, 86, 152)
		}
	}
	sourceIndex := func(id int) int {
		index, _, _ := user32.NewProc("SendMessageW").Call(fields[id], 0x147, 0, 0)
		return int(index)
	}
	loadScreenSources := func() {
		mode := sourceIndex(4030)
		screenSources = windowsMirrorSources(mode == 1)
		list := fields[4031]
		user32.NewProc("SendMessageW").Call(list, 0x14b, 0, 0)
		for _, source := range screenSources {
			user32.NewProc("SendMessageW").Call(list, 0x143, 0, uintptr(unsafe.Pointer(wide(source.title))))
		}
		if len(screenSources) == 0 {
			user32.NewProc("SendMessageW").Call(list, 0x143, 0, uintptr(unsafe.Pointer(wide("No sources available"))))
		}
		user32.NewProc("SendMessageW").Call(list, 0x14e, 0, 0)
		for _, id := range []int{4040, 4041, 4042, 4043} {
			user32.NewProc("EnableWindow").Call(fields[id], uintptr(boolNumber(mode == 2)))
		}
	}
	updateForwardingButtons := func() {
		state := forwarding.snapshot()
		user32.NewProc("EnableWindow").Call(fields[4034], uintptr(boolNumber(!state.running && len(screenSources) > 0)))
		user32.NewProc("EnableWindow").Call(fields[4035], uintptr(boolNumber(state.running)))
		user32.NewProc("EnableWindow").Call(fields[4036], uintptr(boolNumber(state.folder != "")))
	}
	loadAudioOutputs := func() {
		var err error
		audioOutputs, err = windowsAudioOutputs()
		if err != nil {
			audioOutputs = []windowsAudioOutput{{name: "Windows default output"}}
		}
		if len(audioOutputs) == 0 {
			audioOutputs = []windowsAudioOutput{{name: "Windows default output"}}
		}
		if c.WindowsAudioEndpoint != "" {
			found := false
			for _, output := range audioOutputs {
				found = found || output.id == c.WindowsAudioEndpoint
			}
			if !found {
				audioOutputs = append(audioOutputs, windowsAudioOutput{id: c.WindowsAudioEndpoint, name: "Saved output (unavailable)"})
			}
		}
		list := fields[4052]
		user32.NewProc("SendMessageW").Call(list, 0x14b, 0, 0)
		selected := 0
		for i, output := range audioOutputs {
			user32.NewProc("SendMessageW").Call(list, 0x143, 0, uintptr(unsafe.Pointer(wide(output.name))))
			if output.id == c.WindowsAudioEndpoint {
				selected = i
			}
		}
		user32.NewProc("SendMessageW").Call(list, 0x14e, uintptr(selected), 0)
	}
	var buildPage func()
	buildPage = func() {
		if latest, err := readConfig(); err == nil {
			c = latest
		}
		setHomePreviewVisible(pageIndex == 0 && !forwarding.snapshot().running)
		if pageIndex != 0 {
			renderer.close()
		}
		clockPreview = homePreviewPacket{}
		releaseGallery()

		for _, v := range children {
			user32.NewProc("DestroyWindow").Call(v)
		}
		children = nil
		childBounds = map[uintptr]dashboardBounds{}
		editChrome = map[uintptr]bool{}
		captions = captions[:0]
		fields = map[int]uintptr{}
		toggles = map[int]dashboardToggle{}
		for i, s := range dashboardNav {
			bounds := dashboardTabBounds(i, 0)
			button(100+i, s, bounds.x, bounds.y, bounds.width)
		}
		mu.Lock()
		st := state
		q := integrations
		mu.Unlock()
		sectionTabs()
		switch pageIndex {
		case 0:
			button(201, "Minimal", 42, 428, 120)
			button(202, "Desk", 172, 428, 120)
			button(203, "Bedside", 302, 428, 120)
			button(213, "Refresh", 42, 476, 184)
			button(214, "Web dashboard", 238, 476, 184)
			edit(210, "25", 482, 486, 86, false)
			button(211, "Start timer", 580, 484, 134)
			button(212, "Cancel", 726, 484, 134)
			button(215, "Forwarding settings", 42, 571, 205)

		case 1:
			if wallpaperView {
				label("Wallpaper", 42, 150)
				combo(2201, []string{"Loading wallpapers…"}, "", 42, 185, 402)
				button(2211, "‹ Previous", 42, 235, 138)
				button(2212, "Next ›", 190, 235, 138)
				button(2202, "Apply wallpaper", 42, 300, 210)
				button(2203, "Custom / Crop studio", 42, 354, 210)
				user32.NewProc("EnableWindow").Call(fields[2202], 0)
				break
			}
			label("Face", 42, 146)
			button(2220, "‹", 42, 171, 30)
			combo(220, dashboardFaces, st.Face, 77, 174, 141)
			button(2221, "›", 223, 171, 30)
			label("Theme", 270, 146)
			button(2222, "‹", 270, 171, 30)
			combo(221, dashboardThemes, st.Theme, 305, 174, 141)
			button(2223, "›", 451, 171, 30)
			label("Appearance", 42, 214)
			appearance := []string{"Night", "Day", "Auto (07:00-19:00)"}
			a := max(0, min(st.Appearance, 2))
			combo(222, appearance, appearance[a], 42, 242, 211)
			label("Time format", 270, 214)
			formats := []string{"Face default", "12 hour (AM/PM)", "24 hour"}
			format := formats[0]
			if st.ClockFormat != nil {
				if *st.ClockFormat == 12 {
					format = formats[1]
				} else if *st.ClockFormat == 24 {
					format = formats[2]
				}
			}
			combo(2207, formats, format, 270, 242, 211)
			if st.ClockFormat == nil {
				user32.NewProc("EnableWindow").Call(fields[2207], 0)
			}
			combo(2204, []string{"Keep hour display", "Show only the hour at :00", "Show hour and minutes at :00"}, "", 42, 294, 255)
			button(227, "Apply appearance", 309, 291, 172)
			button(2205, "Face and widget studio", 42, 355, 230)
		case 2:
			modeLabel := "Remote Linux hub"
			if effectiveConnectionMode(c) == "direct" {
				modeLabel = "Direct USB to this PC"
			}
			label("Connection mode", 42, 144)
			combo(290, []string{"Direct USB to this PC", "Remote Linux hub"}, modeLabel, 42, 170, 256)
			label("TomTom USB IP", 316, 144)
			edit(291, c.Device, 316, 170, 204, false)
			label("Hub URL", 538, 144)
			edit(230, c.Hub, 538, 170, 326, false)
			label("Certificate fingerprint (SHA-256)", 42, 212)
			edit(231, c.Fingerprint, 42, 238, 410, false)
			label("Access token (blank keeps saved token)", 472, 212)
			edit(232, "", 472, 238, 392, true)
			check(292, "Collect CPU & RAM metrics while Desk mode is visible", c.HubMetrics, 42, 282, 540)
			button(235, "Save connection", 42, 324, 210)
			button(214, "Web dashboard", 270, 324, 210)
			button(293, "Find paired hub", 498, 324, 210)
		case dashboardMediaPage:
			label("Windows media and sensors", 42, 140)
			check(233, "Share Spotify from this PC", c.MediaEnabled, 42, 187, 812)
			check(234, "Show active track in the clock bar", c.MediaStatus, 42, 225, 812)
			check(236, "Use this PC’s CPU temperature", c.WindowsTemperature, 42, 263, 812)
			button(237, "Get sensor modules", 42, 314, 195)
			button(238, "Install PawnIO", 252, 314, 185)
			button(239, "Check sensor", 452, 314, 185)
			button(261, "Authorize sensor", 652, 314, 212)
			check(262, "Look up lyrics when the Lyrics page is open", q.LyricsEnabled == nil || *q.LyricsEnabled, 42, 370, 812)
			button(3315, "Save media settings", 42, 412, 222)
		case 3:
			check(240, "Enable weather on the host hub", q.Weather.Enabled, 42, 142, 480)
			label("Latitude", 42, 182)
			edit(241, fmt.Sprint(q.Weather.Latitude), 42, 210, 240, false)
			label("Longitude", 322, 182)
			edit(242, fmt.Sprint(q.Weather.Longitude), 322, 210, 240, false)
			label("Show weather on the TomTom", 590, 182)
			mode := []string{"Off", "Unusual conditions only", "Always"}
			a := st.Weather
			if a < 0 || a > 2 {
				a = 1
			}
			combo(246, mode, mode[a], 590, 210, 274)
			label("Hot threshold (C)", 42, 260)
			edit(243, fmt.Sprint(q.Weather.Hot), 42, 288, 220, false)
			label("Cold threshold (C)", 322, 260)
			edit(244, fmt.Sprint(q.Weather.Cold), 322, 288, 220, false)
			label("Strong gusts (km/h)", 590, 260)
			edit(245, fmt.Sprint(q.Weather.Wind), 590, 288, 274, false)
			button(247, "Save weather", 42, 342, 220)
			button(2490, "Agenda settings…", 280, 342, 230)
			labelWide("Thunderstorms, heavy rain/snow and your thresholds count as unusual.", 42, 420, 820)
			labelWide("Weather data: Open-Meteo.com (CC BY 4.0). Not official emergency alerts.", 42, 454, 820)
			label("Find a city or town (GeoNames)", 42, 488)
			edit(248, "", 42, 515, 270, false)
			button(249, "Search", 322, 512, 112)
			displayedPlaces = nil
			combo(2480, []string{"Choose a matching place"}, "", 452, 515, 412)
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
			label("Clock mode", 42, 146)
			button(201, "Minimal", 42, 184, 145)
			button(202, "Desk", 201, 184, 145)
			button(203, "Bedside", 360, 184, 145)
			label("Brightness (1–100)", 42, 241)
			edit(223, strconv.Itoa(st.Brightness), 42, 269, 181, false)
			label("UTC offset (minutes)", 257, 241)
			edit(224, strconv.Itoa(st.Offset), 257, 269, 181, false)
			label("Menu timeout (0 = off)", 472, 241)
			edit(228, strconv.Itoa(st.MenuTimeout), 472, 269, 181, false)
			check(225, "Enable telemetry", st.Telemetry != 0, 42, 324, 320)
			check(226, "Enable media controls", st.Media != 0, 42, 362, 320)
			button(3338, "Save device settings", 42, 413, 211)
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
			label("Upcoming events", 42, 146)
			button(2490, "Agenda settings…", 42, 196, 242)
		case dashboardAudioPage:
			label("Screen forwarding", 42, 141)
			combo(4030, []string{"Entire display", "App window", "Display region"}, "", 42, 179, 170)
			combo(4031, []string{"Loading sources…"}, "", 222, 179, 200)
			user32.NewProc("SendMessageW").Call(fields[4031], 0x160, 460, 0)
			button(4032, "Refresh sources", 42, 222, 165)
			check(4033, "Record (100 MB)", false, 220, 224, 202)
			cropFields := []struct {
				id, x        int
				title, value string
			}{{4040, 42, "X", "0"}, {4041, 115, "Y", "0"}, {4042, 188, "Width", "320"}, {4043, 272, "Height", "240"}}
			for _, field := range cropFields {
				label(field.title, field.x, 265)
				edit(field.id, field.value, field.x, 291, 64, false)
			}
			button(4034, "Start sharing", 42, 338, 148)
			button(4035, "Stop", 203, 338, 90)
			button(4036, "Recording", 307, 338, 114)
			label("When closing dashboard", 42, 387)
			closeLabel := map[string]string{"keep": "Keep sharing", "stop": "Stop sharing"}[c.MirrorCloseAction]
			combo(4044, []string{"Ask each time", "Keep sharing", "Stop sharing"}, closeLabel, 42, 417, 227)
			loadScreenSources()
			updateForwardingButtons()

			audio := defaultAudioConfig()
			if q.Audio != nil {
				audio = *q.Audio
			}
			label("Audio forwarding", 483, 141)
			check(4050, "Forward audio to the TomTom", audio.Enabled, 483, 180, 365)
			label("Capture on", 483, 216)
			source := map[string]string{"windows": "Windows PC", "linux": "Linux hub"}[audio.Source]
			combo(4051, []string{"Windows PC", "Linux hub"}, source, 483, 243, 245)
			label("Windows playback device", 483, 281)
			combo(4052, []string{"Windows default output"}, "", 483, 307, 365)
			user32.NewProc("SendMessageW").Call(fields[4052], 0x160, 460, 0)
			loadAudioOutputs()
			user32.NewProc("EnableWindow").Call(fields[4052], uintptr(boolNumber(audio.Source == "windows")))
			label("TomTom volume (1–100)", 483, 347)
			edit(4053, strconv.Itoa(audio.Volume), 483, 375, 110, false)
			button(4054, "Save audio", 483, 425, 140)
			button(4055, "Windows audio mixer", 635, 425, 215)
			button(4056, "Get virtual audio cable…", 483, 469, 225)

			button(4064, "Chrome extension pairing…", 42, 580, 260)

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
			button(4065, "Back to forwarding", 42, 420, 210)

		case 5:
			labelWide("Installed app: "+version+"  ·  TomTom: "+st.Version, 42, 149, 520)
			button(270, "Check for updates", 42, 202, 220)
			button(271, "Update FractureOS", 280, 202, 230)
			labelWide("Updates verify release SHA-256 checksums, close the app, and reopen when ready.", 42, 261, 820)
		}
		var client winRect
		user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client)))
		layoutChildren(int(client.Right))
		if pageIndex == 1 {
			if wallpaperView {
				loadGallery(true)
			} else {
				updateClockSample()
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
			info := (*winMinMaxInfo)(unsafe.Pointer(lp))
			info.MinTrackSize = winPoint{X: dashboardMinimumWidth + dashboardSidebarWidth + 16, Y: 736}
			return 0
		case 0x111:
			id := int(wp & 0xffff)
			notifyCode := wp >> 16
			if notifyCode == 1 {
				switch id {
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
					user32.NewProc("EnableWindow").Call(fields[4052], uintptr(boolNumber(sourceIndex(4051) == 0)))
					return 0
				case 3331:
					deviceQuietControls()
					return 0
				case 220, 221, 222, 2204, 2207:
					updateClockSample()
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
				if get(290) == "Direct USB to this PC" {
					curHub := strings.TrimSpace(get(230))
					if curHub == "" || !strings.HasPrefix(curHub, "https://127.0.0.1:") {
						user32.NewProc("SetWindowTextW").Call(fields[230], uintptr(unsafe.Pointer(wide("https://127.0.0.1:47831"))))
					}
				}
				return 0
			}
			if notifyCode != 0 {
				return 0
			}
			if toggle, ok := toggles[id]; ok {
				toggle.on = !toggle.on
				setToggle(id, toggle)
				if id == 281 {
					noticeControls()
				}
				if id == 3330 {
					deviceQuietControls()
				}
				return 0
			}
			if id >= 100 && id <= 105 {
				wallpaperView = false
				pageIndex = dashboardNavPages[id-100]
				noticeSection, noticeEditor = 0, 0
				buildPage()
				return 0
			}
			if id >= 3000 && id <= 3025 {
				target := id - 3000
				wallpaperView = target == 25
				if wallpaperView {
					target = 1
				}
				pageIndex = target
				noticeSection, noticeEditor = 0, 0
				buildPage()
				return 0
			}
			switch id {
			case 201, 202, 203:
				runCommand("profile " + []string{"minimal", "desk", "bedside"}[id-201])
			case 211:
				v, e := strconv.Atoi(get(210))
				if e == nil && v > 0 && v <= 1440 {
					runCommand(fmt.Sprintf("timer %d", v*60))
				}
			case 212:
				runCommand("timer 0")
			case 213:
				refresh()
			case 215:
				pageIndex = dashboardAudioPage
				buildPage()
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
			case 4032:
				loadScreenSources()
				updateForwardingButtons()
			case 4034:
				index := sourceIndex(4031)
				if index >= 0 && index < len(screenSources) {
					source := screenSources[index]
					if sourceIndex(4030) == 2 {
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
				endpoint := ""
				if i := sourceIndex(4052); i >= 0 && i < len(audioOutputs) {
					endpoint = audioOutputs[i].id
				}
				next := AudioConfig{Enabled: enabled, Source: source, Volume: volume}
				async(func() (string, error) {
					if err := validateAudio(next); err != nil {
						return "", err
					}
					conf, err := readConfig()
					if err != nil {
						return "", err
					}
					q, err := integrationGetContext(windowCtx, conf)
					if err != nil {
						return "", err
					}
					q.Audio = &next
					if _, err = updateConfig(func(current *Config) { current.WindowsAudioEndpoint = endpoint }); err != nil {
						return "", err
					}
					if err = integrationSave(conf, q); err != nil {
						return "", err
					}
					mu.Lock()
					integrations = q
					mu.Unlock()
					return "Audio forwarding settings saved", nil
				})
			case 4055:
				_ = openURL("ms-settings:apps-volume")
			case 4056:
				_ = openURL("https://vb-audio.com/Cable/")
			case 4064:
				pageIndex = dashboardExtensionPage
				buildPage()
			case 4065:
				pageIndex = dashboardAudioPage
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
				var commands []string
				if id == 3338 {
					commands = []string{"brightness " + get(223), "offset " + get(224), "ui-timeout menu " + get(228),
						fmt.Sprintf("feature telemetry %d", boolNumber(checked(225))), fmt.Sprintf("feature media %d", boolNumber(checked(226)))}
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
					return "TomTom settings saved", nil
				})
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
					updateClockSample()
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
			case 3315:
				media, track, temperature, lyrics := checked(233), checked(234), checked(236), checked(262)
				async(func() (string, error) {
					conf, err := updateConfig(func(conf *Config) {
						conf.MediaEnabled, conf.MediaStatus, conf.WindowsTemperature = media, track, temperature
					})
					if err != nil {
						return "", err
					}
					q, err := integrationGet(conf)
					if err != nil {
						return "", err
					}
					q.LyricsEnabled = &lyrics
					if err = integrationSave(conf, q); err != nil {
						return "", err
					}
					mu.Lock()
					integrations = q
					mu.Unlock()
					return "Media settings saved", nil
				})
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
				if get(290) == "Direct USB to this PC" {
					next.ConnectionMode = "direct"
				} else {
					next.ConnectionMode = "hub"
				}
				if dev := strings.TrimSpace(get(291)); dev != "" {
					next.Device = dev
				}
				next.Hub = strings.TrimSpace(get(230))
				next.Fingerprint = strings.TrimSpace(get(231))
				if v := get(232); v != "" {
					next.Token = v
				}
				next.HubMetrics = checked(292)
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
				user32.NewProc("SendMessageW").Call(fields[236], 0xf1, 1, 0)
				async(func() (string, error) {
					e := authorizeSensor()
					return "Approve the sensor helper in Windows, then use Check sensor. The app stays open.", e
				})
			case 270:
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
				async(func() (string, error) { return installUpdate(context.Background()) })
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
					q.Weather = weather
					if e = integrationSave(conf, q); e != nil {
						return "", e
					}
					if _, e = hubCall(conf, fmt.Sprintf("feature weather %d", mode)); e != nil {
						return "", e
					}
					mu.Lock()
					integrations = q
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
			var client winRect
			user32.NewProc("GetClientRect").Call(wnd, uintptr(unsafe.Pointer(&client)))
			if client.Right > 0 {
				layoutChildren(int(client.Right))
			}
			setHomePreviewVisible(pageIndex == 0 && wp != 1 && !forwarding.snapshot().running)
			if wp == 1 {
				renderer.close()
				clockPreview = homePreviewPacket{}
				releaseGallery()
			} else if pageIndex == 1 {
				if wallpaperView && len(gallery.options) == 0 && galleryCancel == nil {
					loadGallery(true)
				} else if !wallpaperView && clockPreview.Model == "" {
					updateClockSample()
				}
			}
			return 0
		case 0x113:
			minimized, _, _ := user32.NewProc("IsIconic").Call(wnd)
			if minimized == 0 && pageIndex == 0 {
				setHomePreviewVisible(!forwarding.snapshot().running)
				timerTicks++
				if timerTicks%3 == 0 {
					refresh()
				} else {
					invalidate()
				}
			} else if minimized == 0 && pageIndex == dashboardAudioPage {
				updateForwardingButtons()
				invalidate()
			} else if minimized == 0 && pageIndex == 4 {
				timerTicks++
				if timerTicks%3 == 0 {
					invalidate()
				}
			}
			return 0
		case 0x8002:
			mu.Lock()
			places, searchComplete := placeResults, placeSearchComplete
			foundHub, originalHub := discoveredHub, discoveryOriginal
			placeResults, placeSearchComplete = nil, false
			discoveredHub, discoveryOriginal = "", ""
			mu.Unlock()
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
			measure := (*struct{ Type, ID, Item, Width, Height uint32 })(unsafe.Pointer(lp))
			if measure.Type == 3 {
				measure.Height = 26
				return 1
			}
			return 0
		case 0x2b:
			item := (*winDrawItem)(unsafe.Pointer(lp))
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
					track = cyanBrush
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
			mu.Lock()
			activeProfile := state.Profile
			mu.Unlock()
			activeNav := item.ID == uint32(100+dashboardNavIndex(pageIndex))
			activeTab := item.ID == uint32(3000+pageIndex) && !wallpaperView || item.ID == 3025 && wallpaperView
			activeSection := pageIndex == 4 && item.ID == uint32(3320+noticeSection)
			isPrimary := item.ID == 211 || item.ID == 227 || item.ID == 235 || item.ID == 247 || item.ID == 253 || item.ID == 271 || item.ID == 3315 || item.ID == 3337 || item.ID == 3338 || item.ID == 4034 || item.ID == 4054
			isProfileActive := (item.ID == 201 && activeProfile == "minimal") || (item.ID == 202 && activeProfile == "desk") || (item.ID == 203 && activeProfile == "bedside")
			fill := raisedBrush
			if activeNav || activeTab || activeSection || isProfileActive || item.State&1 != 0 {
				fill = primaryBrush
			}
			if isPrimary && item.State&4 == 0 {
				fill = cyanBrush
			}
			pen := borderPen
			if activeNav || activeTab || activeSection || isProfileActive || item.State&1 != 0 {
				pen = accentPen
			}
			outer := brush
			if item.ID >= 100 && item.ID <= 105 {
				outer = cardBrush
			} else if item.ID < 3000 || item.ID > 3025 {
				outer = cardBrush
			}
			oldBrush, _, _ := gdi32.NewProc("SelectObject").Call(dc, fill)
			oldPen, _, _ := gdi32.NewProc("SelectObject").Call(dc, pen)
			user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), outer)
			gdi32.NewProc("RoundRect").Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), 14, 14)
			gdi32.NewProc("SelectObject").Call(dc, oldBrush)
			gdi32.NewProc("SelectObject").Call(dc, oldPen)
			oldFont, _, _ := gdi32.NewProc("SelectObject").Call(dc, normal)
			if item.ID >= 100 && item.ID <= 105 {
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
			if item.ID >= 100 && item.ID <= 105 {
				drawDashboardIcon(dc, iconPen, int(item.ID-100), int(r.Left)+10, int(r.Top+r.Bottom)/2-9, 1)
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
			user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&client)), brush)
			clientWidth, clientHeight := dashboardWorkspaceWidth(int(client.Right)), int(client.Bottom)
			sidebar := winRect{0, 0, dashboardSidebarWidth, client.Bottom}
			user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&sidebar)), cardBrush)
			draw := func(s string, x, y, w, h int, f, col uintptr) {
				old, _, _ := gdi32.NewProc("SelectObject").Call(dc, f)
				gdi32.NewProc("SetTextColor").Call(dc, col)
				gdi32.NewProc("SetBkMode").Call(dc, 1)
				r := winRect{int32(x + dashboardSidebarWidth), int32(y), int32(x + w + dashboardSidebarWidth), int32(y + h)}
				user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x800|0x20|0x10)
				gdi32.NewProc("SelectObject").Call(dc, old)
			}
			card := func(x, y, w, h int) {
				old, _, _ := gdi32.NewProc("SelectObject").Call(dc, cardBrush)
				oldPen, _, _ := gdi32.NewProc("SelectObject").Call(dc, borderPen)
				gdi32.NewProc("RoundRect").Call(dc, uintptr(x+dashboardSidebarWidth), uintptr(y), uintptr(x+w+dashboardSidebarWidth), uintptr(y+h), 18, 18)
				gdi32.NewProc("SelectObject").Call(dc, old)
				gdi32.NewProc("SelectObject").Call(dc, oldPen)
			}
			user32.NewProc("DrawIconEx").Call(dc, 16, 25, brandIcon, 30, 30, 0, 0, 3)
			draw("FractureOS", 54-dashboardSidebarWidth, 22, 100, 36, normal, foreground)
			draw("v"+version, 16-dashboardSidebarWidth, 62, dashboardSidebarWidth-20, 24, navFont, muted)
			draw("MAIN", 16-dashboardSidebarWidth, 99, 130, 23, navFont, muted)
			draw("CONNECT", 16-dashboardSidebarWidth, 251, 130, 23, navFont, muted)
			draw("SYSTEM", 16-dashboardSidebarWidth, 317, 130, 23, navFont, muted)
			navIndex := dashboardNavIndex(pageIndex)
			drawDashboardIcon(dc, iconPen, navIndex, dashboardSidebarWidth+27, 33, 1)
			draw(dashboardNav[navIndex], 57, 20, clientWidth-80, 40, titleFont, foreground)
			subtitles := [...]string{"Live TomTom preview and host telemetry", "Clock, local time and device behavior", "Clock faces, themes and wallpaper", "Weather, notifications and connected services", "Hub connection and app updates", "FractureOS release notes"}
			draw(subtitles[navIndex], 57, 58, clientWidth-80, 22, navFont, muted)
			mu.Lock()
			st := state
			note := message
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
				mirrorLabel := dashboardControlBounds(266, 572, 585, 36, clientWidth)
				draw(sharing, mirrorLabel.x, mirrorLabel.y, mirrorLabel.width, mirrorLabel.height, navFont, muted)
				mu.Lock()
				packet := preview
				mu.Unlock()
				previewX := leftCard.x + (leftCard.width-320)/2
				if forwarding.snapshot().running {
					draw("Home preview paused while sharing the PC screen.", leftCard.x+20, 210, leftCard.width-40, 100, normal, muted)
				} else if e := renderer.draw(dc, previewX+dashboardSidebarWidth, 142, packet); e != nil {
					draw(e.Error(), leftCard.x+20, 210, leftCard.width-40, 100, normal, muted)
				}
				summary := "Live home preview · rendered on this PC"
				if forwarding.snapshot().running {
					summary = "PC screen sharing"
				} else if last.IsZero() || time.Since(last) > 10*time.Second {
					summary = "TomTom offline · last cached home preview"
				}
				draw(summary, leftCard.x+18, 394, leftCard.width-36, 24, normal, muted)
				value := func(n int, unit string) string {
					if last.IsZero() || time.Since(last) > 10*time.Second || n < 0 {
						return "Unavailable"
					}
					return fmt.Sprintf("%d%s", n, unit)
				}
				contentX := rightCard.x + 22
				contentWidth := rightCard.width - 44
				hostHeading := "Hub resources"
				hostTarget := "Remote hub · " + c.Hub
				if effectiveConnectionMode(c) == "direct" {
					hostHeading = "Direct USB host"
					hostTarget = "This PC · TomTom " + c.Device
				}
				draw(hostHeading, contentX, 140, contentWidth, 32, sectionFont, foreground)
				draw(hostTarget, contentX, 176, contentWidth, 24, navFont, muted)
				draw("CPU   "+value(st.CPU, "%")+"      RAM   "+value(st.RAM, "%"), contentX, 212, contentWidth, 28, normal, accent)
				draw(func() string {
					if st.TemperaturePC {
						return "PC temp   "
					}
					return "CPU temp   "
				}()+value(func() int {
					if st.TemperatureCPU <= -1000 {
						return -1
					}
					return st.TemperatureCPU / 10
				}(), " C"), contentX, 246, contentWidth, 28, normal, muted)
				draw("Traffic   "+value(st.Traffic, " KiB/s"), contentX, 278, contentWidth, 28, normal, muted)
				weather := "Weather hidden or unavailable"
				if st.WeatherLive && time.Since(last) < 10*time.Second {
					weather = fmt.Sprintf("%.1f C  ·  %s", float64(st.Temperature)/10, weatherDescription(st.WeatherCode))
					if warning := weatherWarningName(st.WeatherWarning); warning != "" {
						prefix := "Warning"
						if st.WeatherAhead != 0 {
							prefix = "Next 6 hours"
						}
						weather = prefix + " · " + warning
					} else if st.Unusual {
						weather += "  !"
					}
				}
				draw(weather, contentX, 314, contentWidth, 38, normal, accent)
				draw("Countdown timer", bottomRightCard.x+22, bottomRightCard.y+16, bottomRightCard.width-44, 30, sectionFont, foreground)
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
						drawBGRA(dc, x+dashboardSidebarWidth, y, previewWidth, previewHeight, galleryFrame)
					} else {
						draw(galleryNote, right.x+16, y+30, right.width-32, 65, normal, muted)
					}
					if len(gallery.options) != 0 {
						draw(fmt.Sprintf("%s   ·   %d/%d", gallery.options[gallery.selected].label, gallery.selected+1, len(gallery.options)),
							right.x+16, y+previewHeight+12, right.width-32, 36, normal, foreground)
					}
				} else {
					draw("Clock preview", right.x+16, right.y+18, right.width-32, 34, sectionFont, foreground)
					if clockPreview.Model != "" {
						if err := renderer.drawSized(dc, x+dashboardSidebarWidth, y, previewWidth, previewHeight, clockPreview); err != nil {
							draw(err.Error(), right.x+16, y+30, right.width-32, 65, normal, muted)
						}
					} else {
						draw(clockPreviewError, right.x+16, y+30, right.width-32, 65, normal, muted)
					}
					draw("Sample with the selected face and theme", right.x+16, y+previewHeight+12, right.width-32, 36, navFont, muted)
				}
			case 2:
				bounds := dashboardFullCardBounds(clientWidth, 126, 250)
				card(bounds.x, bounds.y, bounds.width, bounds.height)
			case dashboardMediaPage:
				bounds := dashboardFullCardBounds(clientWidth, 126, 348)
				card(bounds.x, bounds.y, bounds.width, bounds.height)
			case 3:
				c1 := dashboardFullCardBounds(clientWidth, 126, 268)
				c2 := dashboardFullCardBounds(clientWidth, 406, 158)
				card(c1.x, c1.y, c1.width, c1.height)
				card(c2.x, c2.y, c2.width, c2.height)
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
			case 5, dashboardDevicePage, dashboardQuietPage, dashboardAgendaPage, dashboardTimersPage:
				height := 226
				if pageIndex == dashboardQuietPage || pageIndex == dashboardDevicePage {
					height = 340
				}
				bounds := dashboardFullCardBounds(clientWidth, 126, height)
				card(bounds.x, bounds.y, bounds.width, bounds.height)
			case dashboardExtensionPage:
				bounds := dashboardFullCardBounds(clientWidth, 126, 345)
				card(bounds.x, bounds.y, bounds.width, bounds.height)
			case dashboardAudioPage:
				left, right := dashboardCardBounds(clientWidth)
				card(left.x, left.y, left.width, 510)
				card(right.x, right.y, right.width, 445)
				fwd := forwarding.snapshot()
				draw(fwd.message, left.x+16, 470, left.width-32, 22, navFont, foreground)
				draw(fwd.rate(), left.x+16, 500, left.width-32, 22, navFont, accent)
				if fwd.folder != "" {
					draw("Recording limit: 100 MB", left.x+16, 530, left.width-32, 22, navFont, muted)
				}
				draw("Route apps to the cable in Windows Sound.", right.x+16, 529, right.width-32, 24, navFont, muted)
			case dashboardNewsPage:
				bounds := dashboardFullCardBounds(clientWidth, 100, 355)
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
				x := box.x + dashboardSidebarWidth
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
				bounds := dashboardControlBounds(caption.x, caption.y, width, 24, clientWidth)
				draw(caption.text, bounds.x, bounds.y, bounds.width, bounds.height, normal, foreground)
			}
			if pageIndex == 4 {
				draw(notificationStatus(), 25, clientHeight-80, clientWidth-50, 26, navFont, accent)
			}
			draw(note, 25, clientHeight-48, clientWidth-50, 38, normal, muted)
			user32.NewProc("EndPaint").Call(wnd, uintptr(unsafe.Pointer(&ps)))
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
	windowWidth, windowHeight := 1060, 748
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
	hwnd, _, e = user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(wide("FractureOS — Dashboard"))), 0x02cf0000, uintptr(x), uintptr(y), uintptr(windowWidth), uintptr(windowHeight), 0, 0, instance, 0)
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
	buildPage()
	user32.NewProc("ShowWindow").Call(hwnd, 1)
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
		handled, _, _ := user32.NewProc("IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			user32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	return nil
}
