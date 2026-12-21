//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	setupAPI           = syscall.NewLazyDLL("setupapi.dll")
	winUSB             = syscall.NewLazyDLL("winusb.dll")
	usbGUID            = windowsUSBGUID{0xf232e7cd, 0x4322, 0x47c6, [8]byte{0xb1, 0x84, 0x1e, 0x57, 0xb4, 0x1c, 0x6d, 0x09}}
	errNoWindowsRawUSB = errors.New("no matching FractureOS USB device found")
	usbSubmitTransfer  = func(op string, usb uintptr, pipe byte, p []byte, ov *syscall.Overlapped) (uintptr, error) {
		ok, _, err := winUSB.NewProc(op).Call(usb, uintptr(pipe), uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)), 0, uintptr(unsafe.Pointer(ov)))
		return ok, err
	}
	usbTransferResult = func(usb uintptr, ov *syscall.Overlapped, count *uint32) (uintptr, error) {
		ok, _, err := winUSB.NewProc("WinUsb_GetOverlappedResult").Call(usb, uintptr(unsafe.Pointer(ov)), uintptr(unsafe.Pointer(count)), 1)
		return ok, err
	}
	usbCancelTransfers = func(handle syscall.Handle) { kernel32.NewProc("CancelIoEx").Call(uintptr(handle), 0) }
	usbFreeInterface   = func(usb uintptr) { winUSB.NewProc("WinUsb_Free").Call(usb) }
	usbCloseDevice     = syscall.CloseHandle
)

type windowsUSBGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type windowsUSBInterface struct {
	Size     uint32
	GUID     windowsUSBGUID
	Flags    uint32
	Reserved uintptr
}

type windowsUSBDeviceDescriptor struct {
	Length, Type                byte
	USB                         uint16
	Class, Subclass, Protocol   byte
	MaxPacket                   byte
	Vendor, Product, Device     uint16
	Manufacturer, ProductString byte
	Serial, Configurations      byte
}

type windowsUSBInterfaceDescriptor struct {
	Length, Type, Number, Alternate, Endpoints, Class, Subclass, Protocol, String byte
}

type windowsUSBPipe struct {
	Type      uint32
	ID        byte
	MaxPacket uint16
	Interval  byte
}

type windowsRawUSB struct {
	mu                 sync.Mutex
	wg                 sync.WaitGroup
	handle             syscall.Handle
	usb                uintptr
	closed             bool
	readMu             sync.Mutex
	readPacketSize     int
	readBuffer         [512]byte
	readStart, readEnd int
}

func windowsUSBError(op string, err error) error {
	if err == nil || errors.Is(err, syscall.Errno(0)) {
		return fmt.Errorf("%s failed", op)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// openWindowsRawUSB is intentionally explicit about identity: shared test IDs
// must never become release defaults. It verifies descriptors before use.
func openWindowsRawUSB(vendor, product uint16) (*windowsRawUSB, error) {
	return openWindowsRawUSBPacketSize(vendor, product, rawUSBPacketSize)
}

func openWindowsRawUSBPacketSize(vendor, product, packetSize uint16) (*windowsRawUSB, error) {
	if vendor == 0 || product == 0 {
		return nil, errors.New("a USB vendor and product ID are required")
	}
	if packetSize != rawUSBPacketSize && packetSize != 512 {
		return nil, errors.New("unsupported USB pipe packet size")
	}
	list, _, err := setupAPI.NewProc("SetupDiGetClassDevsW").Call(
		uintptr(unsafe.Pointer(&usbGUID)), 0, 0, 0x02|0x10)
	if list == ^uintptr(0) {
		return nil, windowsUSBError("enumerate USB interfaces", err)
	}
	defer setupAPI.NewProc("SetupDiDestroyDeviceInfoList").Call(list)
	for index := uint32(0); ; index++ {
		entry := windowsUSBInterface{Size: uint32(unsafe.Sizeof(windowsUSBInterface{}))}
		ok, _, callErr := setupAPI.NewProc("SetupDiEnumDeviceInterfaces").Call(
			list, 0, uintptr(unsafe.Pointer(&usbGUID)), uintptr(index), uintptr(unsafe.Pointer(&entry)))
		if ok == 0 {
			if errors.Is(callErr, syscall.Errno(259)) {
				return nil, errNoWindowsRawUSB
			}
			return nil, windowsUSBError("enumerate USB interface", callErr)
		}
		var needed uint32
		setupAPI.NewProc("SetupDiGetDeviceInterfaceDetailW").Call(list, uintptr(unsafe.Pointer(&entry)), 0, 0, uintptr(unsafe.Pointer(&needed)), 0)
		if needed < 8 || needed > 65536 || needed%2 != 0 {
			return nil, errors.New("invalid USB interface path size")
		}
		detail := make([]byte, needed)
		// Both supported Windows architectures are 64-bit; the detail struct's
		// cbSize is 8 while its UTF-16 DevicePath begins at byte offset 4.
		*(*uint32)(unsafe.Pointer(&detail[0])) = 8
		ok, _, callErr = setupAPI.NewProc("SetupDiGetDeviceInterfaceDetailW").Call(
			list, uintptr(unsafe.Pointer(&entry)), uintptr(unsafe.Pointer(&detail[0])), uintptr(needed), uintptr(unsafe.Pointer(&needed)), 0)
		if ok == 0 {
			return nil, windowsUSBError("read USB interface path", callErr)
		}
		pathChars := unsafe.Slice((*uint16)(unsafe.Pointer(&detail[4])), (len(detail)-4)/2)
		path := syscall.UTF16ToString(pathChars)
		if path == "" {
			return nil, errors.New("empty USB interface path")
		}
		// Other WinUSB devices may deny access or expose incompatible pipes.
		// Skip known unrelated USB identities before opening them; the target
		// descriptor is still verified after opening.
		if match, known := windowsUSBPathMatches(path, vendor, product); known && !match {
			continue
		}
		link, matched, openErr := openWindowsUSBPath(path, vendor, product, packetSize)
		if openErr != nil {
			return nil, openErr
		}
		if matched {
			return link, nil
		}
	}
}

// PnP can report the device ready several seconds before its WinUSB
// interface is registered. Wait for the interface, bounded by the caller.
func waitForWindowsRawUSB(ctx context.Context, vendor, product uint16) (*windowsRawUSB, error) {
	return waitForWindowsRawUSBPacketSize(ctx, vendor, product, rawUSBPacketSize)
}

func waitForWindowsRawUSBPacketSize(ctx context.Context, vendor, product, packetSize uint16) (*windowsRawUSB, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		link, err := openWindowsRawUSBPacketSize(vendor, product, packetSize)
		if err == nil || !errors.Is(err, errNoWindowsRawUSB) {
			return link, err
		}
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

// The explicit identity has no production default. Only read-only status is
// retried while the gadget reinitializes; callers own the returned session.
func waitForWindowsRawUSBSession(ctx context.Context, vendor, product uint16) (*rawUSBSession, error) {
	return waitForWindowsRawUSBSessionPacketSize(ctx, vendor, product, rawUSBPacketSize)
}

func waitForWindowsRawUSBSessionPacketSize(ctx context.Context, vendor, product, packetSize uint16) (*rawUSBSession, error) {
	if vendor == 0 || product == 0 {
		return nil, errors.New("a USB vendor and product ID are required")
	}
	return waitForRawUSBReady(ctx, func(ctx context.Context) (*rawUSBSession, error) {
		link, err := waitForWindowsRawUSBPacketSize(ctx, vendor, product, packetSize)
		if err != nil {
			return nil, err
		}
		attempt, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		return newResetRawUSBSession(attempt, link)
	}, 23)
}

func openWindowsUSBPath(path string, vendor, product, packetSize uint16) (*windowsRawUSB, bool, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, false, err
	}
	handle, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL|syscall.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, false, fmt.Errorf("open USB device: %w", err)
	}
	link := &windowsRawUSB{handle: handle, readPacketSize: int(packetSize)}
	ok, _, callErr := winUSB.NewProc("WinUsb_Initialize").Call(uintptr(handle), uintptr(unsafe.Pointer(&link.usb)))
	if ok == 0 {
		_ = syscall.CloseHandle(handle)
		return nil, false, windowsUSBError("initialize WinUSB", callErr)
	}
	matched := false
	defer func() {
		if !matched {
			winUSB.NewProc("WinUsb_Free").Call(link.usb)
			_ = syscall.CloseHandle(handle)
		}
	}()
	var descriptor windowsUSBDeviceDescriptor
	var count uint32
	ok, _, callErr = winUSB.NewProc("WinUsb_GetDescriptor").Call(link.usb, 1, 0, 0,
		uintptr(unsafe.Pointer(&descriptor)), unsafe.Sizeof(descriptor), uintptr(unsafe.Pointer(&count)))
	if ok == 0 || count != uint32(unsafe.Sizeof(descriptor)) {
		return nil, false, windowsUSBError("read USB device descriptor", callErr)
	}
	if descriptor.Vendor != vendor || descriptor.Product != product {
		return nil, false, nil
	}
	var iface windowsUSBInterfaceDescriptor
	ok, _, callErr = winUSB.NewProc("WinUsb_QueryInterfaceSettings").Call(link.usb, 0, uintptr(unsafe.Pointer(&iface)))
	if ok == 0 {
		return nil, false, windowsUSBError("read USB interface descriptor", callErr)
	}
	seenOut, seenIn := false, false
	var pipes []string
	for i := byte(0); i < iface.Endpoints; i++ {
		var pipe windowsUSBPipe
		ok, _, callErr = winUSB.NewProc("WinUsb_QueryPipe").Call(link.usb, 0, uintptr(i), uintptr(unsafe.Pointer(&pipe)))
		if ok == 0 {
			return nil, false, windowsUSBError("read USB pipe descriptor", callErr)
		}
		pipes = append(pipes, fmt.Sprintf("%02x:type=%d,max=%d", pipe.ID, pipe.Type, pipe.MaxPacket))
		if pipe.Type == 2 && pipe.MaxPacket == packetSize {
			seenOut = seenOut || pipe.ID == 0x01
			seenIn = seenIn || pipe.ID == 0x82
		}
	}
	if !seenOut || !seenIn {
		return nil, false, fmt.Errorf("expected full-speed USB bulk endpoints were not found (%v)", pipes)
	}
	timeout := uint32(3000)
	for _, pipe := range []byte{0x01, 0x82} {
		ok, _, callErr = winUSB.NewProc("WinUsb_SetPipePolicy").Call(link.usb, uintptr(pipe), 3,
			unsafe.Sizeof(timeout), uintptr(unsafe.Pointer(&timeout)))
		if ok == 0 {
			return nil, false, windowsUSBError("set USB timeout", callErr)
		}
	}
	matched = true
	return link, true, nil
}

// transfer submits while holding mu so Close cannot cancel before submission.
// The OVERLAPPED and buffer stay pinned and owned until completion, including
// after CancelIoEx: cancellation requests do not themselves complete an I/O.
func (w *windowsRawUSB) transfer(op string, pipe byte, p []byte) (int, error) {
	event, _, eventErr := kernel32.NewProc("CreateEventW").Call(0, 1, 0, 0)
	if event == 0 {
		return 0, windowsUSBError("create USB completion event", eventErr)
	}
	defer syscall.CloseHandle(syscall.Handle(event))
	overlap := new(syscall.Overlapped)
	overlap.HEvent = syscall.Handle(event)
	var pins runtime.Pinner
	pins.Pin(overlap)
	pins.Pin(&p[0])
	defer pins.Unpin()
	var count uint32
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return 0, io.ErrClosedPipe
	}
	w.wg.Add(1)
	usb := w.usb
	ok, callErr := usbSubmitTransfer(op, usb, pipe, p, overlap)
	w.mu.Unlock()
	defer w.wg.Done()
	if ok != 0 || errors.Is(callErr, syscall.Errno(997)) { // immediate completion or ERROR_IO_PENDING
		ok, callErr = usbTransferResult(usb, overlap, &count)
	}
	runtime.KeepAlive(p)
	runtime.KeepAlive(overlap)
	if ok == 0 {
		w.mu.Lock()
		closed := w.closed
		w.mu.Unlock()
		if closed {
			return int(count), io.ErrClosedPipe
		}
		return int(count), windowsUSBError(op, callErr)
	}
	return int(count), nil
}

func (w *windowsRawUSB) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(p) > rawUSBPacketSize {
		p = p[:rawUSBPacketSize]
	}
	w.readMu.Lock()
	defer w.readMu.Unlock()
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	if closed {
		return 0, io.ErrClosedPipe
	}
	if w.readStart < w.readEnd {
		n := copy(p, w.readBuffer[w.readStart:w.readEnd])
		w.readStart += n
		return n, nil
	}
	for {
		count, err := w.transfer("WinUsb_ReadPipe", 0x82, w.readBuffer[:w.readPacketSize])
		if err == nil {
			if count > w.readPacketSize {
				return 0, errors.New("invalid USB read length")
			}
			w.readStart, w.readEnd = 0, int(count)
			n := copy(p, w.readBuffer[:w.readEnd])
			w.readStart = n
			return n, nil
		}
		w.mu.Lock()
		closed := w.closed
		w.mu.Unlock()
		if closed {
			return int(count), io.ErrClosedPipe
		}
		if errors.Is(err, syscall.Errno(121)) { // idle transfer timeout
			continue
		}
		return count, err
	}
}

func (w *windowsRawUSB) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(p) > rawUSBPacketSize {
		return 0, errors.New("USB packet exceeds full-speed endpoint size")
	}
	return w.transfer("WinUsb_WritePipe", 0x01, p)
}

// WinUSB handles packetization on the default bulk OUT pipe. Only the
// authenticated screen sink opts in. Keep each submission within one mux
// payload so cancellation, stream ordering and credit limits stay intact.
func (w *windowsRawUSB) writeUSBBulk(p []byte) (int, error) {
	if len(p) == 0 || len(p) > rawUSBMaxPayload {
		return 0, errors.New("invalid WinUSB bulk transfer size")
	}
	return w.transfer("WinUsb_WritePipe", 0x01, p)
}

func (w *windowsRawUSB) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	handle, usb := w.handle, w.usb
	w.mu.Unlock()
	usbCancelTransfers(handle)
	w.wg.Wait()
	usbFreeInterface(usb)
	return usbCloseDevice(handle)
}
