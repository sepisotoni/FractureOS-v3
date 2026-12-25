package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var shell32 = syscall.NewLazyDLL("shell32.dll")

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func readConfigFile(path string) ([]byte, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// A config reader can finish reading the previous snapshot while the tray
	// atomically replaces its directory entry with a new one.
	for attempt := 0; ; attempt++ {
		handle, openErr := syscall.CreateFile(name, syscall.GENERIC_READ,
			syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
			nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if openErr == nil {
			file := os.NewFile(uintptr(handle), path)
			defer file.Close()
			return io.ReadAll(file)
		}
		if attempt == 9 || !(errors.Is(openErr, syscall.Errno(32)) || errors.Is(openErr, syscall.Errno(33))) {
			return nil, &os.PathError{Op: "open", Path: path, Err: openErr}
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func replaceFile(a, b string) error {
	ok, _, e := kernel32.NewProc("MoveFileExW").Call(uintptr(unsafe.Pointer(wide(a))), uintptr(unsafe.Pointer(wide(b))), 9)
	if ok == 0 {
		return e
	}
	return nil
}
func openURL(url string) error {
	r, _, _ := shell32.NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(wide("open"))), uintptr(unsafe.Pointer(wide(url))), 0, 0, 1)
	if r <= 32 {
		return fmt.Errorf("browser launch failed (%d)", r)
	}
	return nil
}

const (
	trayWindowClass      = "FractureOSv3Tray"
	dashboardWindowClass = "FractureOSNativeDashboard"
	wmOpenDashboard      = 0x8003
	wmDashboardClosed    = 0x8004
)

func platformDefault() error   { return platformTray() }
func platformDashboard() error { return runTray(true) }
func platformTray() error      { return runTray(false) }

func findAppWindow(class string) uintptr {
	window, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(wide(class))), 0)
	return window
}

type winFileTime struct{ Low, High uint32 }

func fileTimeUint64(t winFileTime) uint64 { return uint64(t.High)<<32 | uint64(t.Low) }

type winMemoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func windowsCPUSample() (uint64, uint64, error) {
	var idle, kernel, user winFileTime
	ok, _, err := kernel32.NewProc("GetSystemTimes").Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if ok == 0 {
		return 0, 0, err
	}
	idleTicks := fileTimeUint64(idle)
	totalTicks := fileTimeUint64(kernel) + fileTimeUint64(user)
	return totalTicks, idleTicks, nil
}

func windowsMemoryPercent() (int, error) {
	var mem winMemoryStatusEx
	mem.Length = uint32(unsafe.Sizeof(mem))
	ok, _, err := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&mem)))
	if ok == 0 {
		return 0, err
	}
	if mem.MemoryLoad > 100 {
		return 100, nil
	}
	return int(mem.MemoryLoad), nil
}

func metricsWorker() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	total, idle, e := windowsCPUSample()
	if e != nil {
		return e
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			c, e := readConfig()
			if e != nil || !c.HubMetrics {
				return nil
			}
			newTotal, newIdle, e := windowsCPUSample()
			if e != nil {
				continue
			}
			usage := 0
			if newTotal > total && newIdle >= idle && newIdle-idle <= newTotal-total {
				usage = int(100 * (newTotal - total - (newIdle - idle)) / (newTotal - total))
			}
			total, idle = newTotal, newIdle
			memory, e := windowsMemoryPercent()
			if e != nil {
				continue
			}
			_, _ = hubCall(c, fmt.Sprintf("stats-bundle %d,%d,-1000,-1,-1 pc", usage, memory))
		}
	}
}

func platformUninstall() error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "unins000.exe")); err == nil {
		return exec.Command(filepath.Join(filepath.Dir(exe), "unins000.exe")).Start()
	}
	legacyScript := filepath.Join(filepath.Dir(exe), "uninstall.ps1")
	if _, err := os.Stat(legacyScript); err == nil {
		return exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", legacyScript).Start()
	}
	script := `$exe = [IO.Path]::GetFullPath($env:FRACTURE_EXE)
$packages = @(Get-AppxPackage | Where-Object {
  $root = [IO.Path]::GetFullPath($_.InstallLocation).TrimEnd('\') + '\'
  $exe.StartsWith($root, [StringComparison]::OrdinalIgnoreCase)
})
if ($packages.Count -ne 1) { throw 'FractureOS Store package was not found' }
Remove-AppxPackage -Package $packages[0].PackageFullName`
	cmd := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.Env = append(os.Environ(), "FRACTURE_EXE="+exe)
	return cmd.Start()
}

type point struct{ X, Y int32 }
type msg struct {
	Wnd            uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Point          point
	Private        uint32
}
type wndclass struct {
	Style                              uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
}
type notify struct {
	Size                uint32
	Wnd                 uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	Guid                [16]byte
	Balloon             uintptr
}

func directHubSupervisor(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var hubCancel context.CancelFunc
	var hubDone chan error
	var active Config
	stopHub := func() {
		if hubCancel != nil {
			hubCancel()
			<-hubDone
			hubCancel = nil
			hubDone = nil
		}
	}
	defer stopHub()
	check := func() {
		c, err := readConfig()
		if err != nil || effectiveConnectionMode(c) != "direct" {
			stopHub()
			active = Config{}
			return
		}
		if hubCancel != nil && (active.Listen != c.Listen || active.Device != c.Device || active.Token != c.Token || active.RawUSBVendor != c.RawUSBVendor || active.RawUSBProduct != c.RawUSBProduct) {
			stopHub()
		}
		if hubCancel != nil {
			return
		}
		configureDirectConnection(&c)
		if err = identity(&c); err != nil {
			log.Printf("direct USB identity: %v", err)
			return
		}
		hubCtx, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		active = c
		hubCancel, hubDone = cancel, done
		go func() {
			if experimentalWinUSB(c) {
				done <- serveWindowsRawUSBHub(hubCtx, c)
			} else {
				done <- serveWithContext(hubCtx, false)
			}
		}()
	}
	check()
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-hubDone:
			if hubCancel != nil {
				hubCancel()
			}
			hubCancel, hubDone = nil, nil
			if err != nil && ctx.Err() == nil {
				log.Printf("direct usb hub: %v", err)
			}
		case <-ticker.C:
			check()
		}
	}
}

func runTray(openDashboard bool) error {
	// Take the single-instance mutex before starting any supervisor: a second
	// launch must not spawn workers or bind the hub before it notices it is a duplicate.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mutex, _, last := kernel32.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(wide("Local\\FractureOS-v3-tray"))))
	if mutex == 0 {
		return last
	}
	defer kernel32.NewProc("CloseHandle").Call(mutex)
	if last == syscall.Errno(183) {
		if !openDashboard {
			return nil
		}
		// An earlier launch may still be registering the tray window.
		for attempts := 0; attempts < 60; attempts++ {
			if tray := findAppWindow(trayWindowClass); tray != 0 {
				var pid uint32
				user32.NewProc("GetWindowThreadProcessId").Call(tray, uintptr(unsafe.Pointer(&pid)))
				user32.NewProc("AllowSetForegroundWindow").Call(uintptr(pid))
				if posted, _, _ := user32.NewProc("PostMessageW").Call(tray, wmOpenDashboard, 0, 0); posted != 0 {
					return nil
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		return errors.New("The FractureOS tray is running but did not respond")
	}
	mediaContext, stopMedia := context.WithCancel(context.Background())
	mediaDone := make(chan struct{})
	audioDone := make(chan struct{})
	tempDone := make(chan struct{})
	notificationDone := make(chan struct{})
	hubDone := make(chan struct{})
	wallpaperDone := make(chan struct{})
	chromeExtensionDone := make(chan struct{})
	defer func() {
		stopMedia()
		<-mediaDone
		<-audioDone
		<-tempDone
		<-notificationDone
		<-hubDone
		<-wallpaperDone
		<-chromeExtensionDone
	}()
	go func() { defer close(mediaDone); localMediaSupervisor(mediaContext) }()
	// The tray owns the only Windows audio supervisor. In Direct USB mode the
	// in-process hub is started with startAudio=false (directHubSupervisor); this
	// supervisor reaches that hub over HTTPS at c.Hub, so Direct mode is covered.
	go func() { defer close(audioDone); audioSupervisor(mediaContext, nil, "windows") }()
	go func() { defer close(tempDone); windowsTemperatureSupervisor(mediaContext) }()
	go func() { defer close(notificationDone); windowsNotificationSupervisor(mediaContext) }()
	go func() { defer close(hubDone); directHubSupervisor(mediaContext) }()
	go func() { defer close(wallpaperDone); remotePCWallpaperSupervisor(mediaContext) }()
	go func() {
		defer close(chromeExtensionDone)
		if err := chromeExtensionServerContext(mediaContext); err != nil && mediaContext.Err() == nil {
			log.Printf("Chrome extension host: %v", err)
		}
	}()
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	icon := appIcon(instance)
	var data notify
	notifyProc := shell32.NewProc("Shell_NotifyIconW")
	taskbar, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	forwarding := &windowsForwarding{ctx: mediaContext}
	defer forwarding.stopAndWait()
	var dashboardOpen bool
	var trayWindow uintptr
	settingsLaunch := func() {
		if window := findAppWindow(dashboardWindowClass); window != 0 {
			user32.NewProc("PostMessageW").Call(window, wmOpenDashboard, 0, 0)
			return
		}
		if dashboardOpen {
			return
		}
		dashboardOpen = true
		tray := trayWindow
		go func() {
			if err := runDashboard(mediaContext, forwarding); err != nil && mediaContext.Err() == nil {
				log.Printf("dashboard: %v", err)
			}
			user32.NewProc("PostMessageW").Call(tray, wmDashboardClosed, 0, 0)
		}()
	}
	callback := syscall.NewCallback(func(hwnd uintptr, message uint32, wparam, lparam uintptr) uintptr {
		if uintptr(message) == taskbar {
			notifyProc.Call(0, uintptr(unsafe.Pointer(&data)))
			return 0
		}
		switch message {
		case wmOpenDashboard:
			settingsLaunch()
			return 0
		case wmDashboardClosed:
			dashboardOpen = false
			return 0
		case 0x8001:
			if lparam == 0x203 {
				settingsLaunch()
				return 0
			}
			if lparam == 0x205 {
				menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
				status := strings.NewReplacer("\r", " ", "\n", " ").Replace(notificationStatus())
				status = noticeText(status, 96)
				user32.NewProc("AppendMenuW").Call(menu, 0x3, 0, uintptr(unsafe.Pointer(wide("Notifications: "+status))))
				for i, label := range []string{"Dashboard & settings", "Minimal clock", "Desk clock", "Bedside clock", "Exit"} {
					user32.NewProc("AppendMenuW").Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(wide(label))))
				}
				if forwarding.snapshot().running {
					user32.NewProc("AppendMenuW").Call(menu, 0, 6, uintptr(unsafe.Pointer(wide("Stop screen forwarding"))))
				}
				var pt point
				user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
				user32.NewProc("SetForegroundWindow").Call(hwnd)
				choice, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x100, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
				user32.NewProc("DestroyMenu").Call(menu)
				switch choice {
				case 1:
					settingsLaunch()
				case 2, 3, 4:
					profile := []string{"minimal", "desk", "bedside"}[int(choice)-2]
					go func() {
						c, e := readConfig()
						if e == nil {
							_, e = hubCall(c, "profile "+profile)
						}
						if e != nil {
							user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide(e.Error()))), uintptr(unsafe.Pointer(wide("FractureOS"))), 0x10)
						}
					}()
				case 6:
					forwarding.stop()
				case 5:
					user32.NewProc("DestroyWindow").Call(hwnd)
				}
				return 0
			}
		case 0x10:
			user32.NewProc("DestroyWindow").Call(hwnd)
			return 0
		case 2:
			notifyProc.Call(2, uintptr(unsafe.Pointer(&data)))
			user32.NewProc("PostQuitMessage").Call(0)
			return 0
		}
		ret, _, _ := user32.NewProc("DefWindowProcW").Call(hwnd, uintptr(message), wparam, lparam)
		return ret
	})
	name := wide(trayWindowClass)
	wc := wndclass{Proc: callback, Instance: instance, Icon: icon, Name: name}
	atom, _, e := user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return e
	}
	hwnd, _, e := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(wide("FractureOS"))), 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if hwnd == 0 {
		return e
	}
	trayWindow = hwnd
	data = notify{Size: uint32(unsafe.Sizeof(notify{})), Wnd: hwnd, ID: 1, Flags: 7, Callback: 0x8001, Icon: icon}
	copy(data.Tip[:], syscall.StringToUTF16("FractureOS v3 - right click for controls"))
	ok, _, e := notifyProc.Call(0, uintptr(unsafe.Pointer(&data)))
	if ok == 0 {
		return e
	}
	if openDashboard {
		settingsLaunch()
	}
	var m msg
	for {
		r, _, e := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == -1 {
			return e
		}
		if r == 0 {
			break
		}
		user32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

var (
	jobOnce   sync.Once
	jobHandle uintptr
)

// workerJob is a job object that kills every process in it when its last
// handle closes. The handle is never closed explicitly: it is released when this
// process ends for any reason (exit, crash, End Task), so workers cannot be
// orphaned and duplicated by the next tray start.
func workerJob() uintptr {
	jobOnce.Do(func() {
		h, _, err := kernel32.NewProc("CreateJobObjectW").Call(0, 0)
		if h == 0 {
			log.Printf("job object: create failed: %v", err)
			return
		}
		var info jobExtendedLimit
		info.Basic.LimitFlags = jobLimitKillOnClose
		r, _, err := kernel32.NewProc("SetInformationJobObject").Call(h, jobObjectExtendedLimitInfo, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
		if r == 0 {
			log.Printf("job object: set limits failed: %v", err)
			kernel32.NewProc("CloseHandle").Call(h)
			return
		}
		jobHandle = h
	})
	return jobHandle
}

// trackChild puts a started worker into the kill-on-close job. Failure is
// logged and otherwise ignored: the worker still runs, it just is not tied to us.
func trackChild(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	job := workerJob()
	if job == 0 {
		return
	}
	h, _, err := kernel32.NewProc("OpenProcess").Call(processSetQuota|processTerminate, 0, uintptr(cmd.Process.Pid))
	if h == 0 {
		log.Printf("job object: open pid %d failed: %v", cmd.Process.Pid, err)
		return
	}
	defer kernel32.NewProc("CloseHandle").Call(h)
	if r, _, err := kernel32.NewProc("AssignProcessToJobObject").Call(job, h); r == 0 {
		log.Printf("job object: assign pid %d failed: %v", cmd.Process.Pid, err)
	}
}
