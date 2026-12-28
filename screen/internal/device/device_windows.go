// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

var (
	modHID      = windows.NewLazySystemDLL("hid.dll")
	modSetupAPI = windows.NewLazySystemDLL("setupapi.dll")

	procHidDGetHidGuid        = modHID.NewProc("HidD_GetHidGuid")
	procHidDGetAttributes     = modHID.NewProc("HidD_GetAttributes")
	procHidDGetPreparsedData  = modHID.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData = modHID.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps           = modHID.NewProc("HidP_GetCaps")
	procHidDSetFeature        = modHID.NewProc("HidD_SetFeature")
	procHidDGetFeature        = modHID.NewProc("HidD_GetFeature")

	procSetupDiGetClassDevsW             = modSetupAPI.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces      = modSetupAPI.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetailW = modSetupAPI.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList     = modSetupAPI.NewProc("SetupDiDestroyDeviceInfoList")
)

const (
	digcfPresent         = 0x02
	digcfDeviceInterface = 0x10
	hidpStatusSuccess    = 0x00110000

	streamWriteTimeout = 5 * time.Second
	maxWaitMillis      = windows.INFINITE - 1
)

type spDeviceInterfaceData struct {
	size     uint32
	class    windows.GUID
	flags    uint32
	reserved uintptr
}

type hiddAttributes struct {
	size      uint32
	vendorID  uint16
	productID uint16
	version   uint16
}

type hidpCaps struct {
	usage, usagePage                uint16
	inputLen, outputLen, featureLen uint16
	reserved                        [17]uint16
	counts                          [10]uint16
}

func Open() (Device, error) {
	if err := find(procHidDSetFeature, procHidDGetFeature); err != nil {
		return nil, err
	}
	cs, idx, err := kb7Layout.look()
	if err != nil {
		return nil, err
	}
	var hs [numRoles]windows.Handle
	for r, i := range idx {
		h, err := openRW(cs[i].Path)
		if err != nil {
			for _, o := range hs[:r] {
				windows.CloseHandle(o)
			}
			return nil, fmt.Errorf("device: open %s collection: %w", kb7Layout.Parts[r].Name, err)
		}
		hs[r] = h
	}
	d, err := newWinDevice(hs[roleStream], hs[roleFeature], cs[idx[roleFeature]].FeatureLen,
		inputCollection{hs[roleNotify], cs[idx[roleNotify]].InputLen},
		inputCollection{hs[roleTouch], cs[idx[roleTouch]].InputLen})
	if err != nil {
		return nil, err
	}
	d.usbRelease = cs[idx[roleFeature]].Release
	return d, nil
}

func hidPaths() ([]string, error) {
	var guid windows.GUID
	procHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&guid)))
	set, _, e := procSetupDiGetClassDevsW.Call(uintptr(unsafe.Pointer(&guid)), 0, 0, digcfPresent|digcfDeviceInterface)
	if windows.Handle(set) == windows.InvalidHandle {
		return nil, callErr(false, e, "SetupDiGetClassDevsW")
	}
	defer procSetupDiDestroyDeviceInfoList.Call(set)

	detailSize := uint32(8)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		detailSize = 6
	}
	var paths []string
	for i := 0; ; i++ {
		data := spDeviceInterfaceData{size: uint32(unsafe.Sizeof(spDeviceInterfaceData{}))}
		r, _, e := procSetupDiEnumDeviceInterfaces.Call(set, 0, uintptr(unsafe.Pointer(&guid)), uintptr(i), uintptr(unsafe.Pointer(&data)))
		if uint32(r) == 0 {
			if errors.Is(e, windows.ERROR_NO_MORE_ITEMS) {
				return paths, nil
			}
			return nil, callErr(false, e, "SetupDiEnumDeviceInterfaces")
		}
		var need uint32
		procSetupDiGetDeviceInterfaceDetailW.Call(set, uintptr(unsafe.Pointer(&data)), 0, 0, uintptr(unsafe.Pointer(&need)), 0)
		if need <= 4 {
			continue
		}
		buf := make([]uint32, (need+3)/4)
		buf[0] = detailSize
		r, _, _ = procSetupDiGetDeviceInterfaceDetailW.Call(set, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*4), 0, 0)
		if uint32(r) == 0 {
			continue
		}
		paths = append(paths, windows.UTF16PtrToString((*uint16)(unsafe.Pointer(&buf[1]))))
	}
}

func openRW(path string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
}

func callErr(ok bool, e error, name string) error {
	if ok {
		return nil
	}
	var errno syscall.Errno
	if errors.As(e, &errno) && errno != 0 {
		return errno
	}
	return errors.New(name + " failed")
}

func hidSetFeature(h windows.Handle, buf []byte) error {
	r, _, e := procHidDSetFeature.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return callErr(byte(r) != 0, e, "HidD_SetFeature")
}

func hidGetFeature(h windows.Handle, buf []byte) error {
	r, _, e := procHidDGetFeature.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return callErr(byte(r) != 0, e, "HidD_GetFeature")
}

var errStopped = errors.New("device: stopped")

func gone(err error, transfer bool) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	switch errno {
	case windows.ERROR_DEVICE_NOT_CONNECTED, windows.ERROR_DEVICE_REMOVED,
		windows.ERROR_BAD_COMMAND, windows.ERROR_FILE_NOT_FOUND:
		return true
	case windows.ERROR_GEN_FAILURE:
		return transfer
	}
	return false
}

func osNoAnswer(err error) bool { return errors.Is(err, windows.ERROR_SEM_TIMEOUT) }

func ioErr(op string, err error, transfer bool) error {
	switch {
	case errors.Is(err, ErrTimeout):
		return ErrTimeout
	case errors.Is(err, errStopped):
		return ErrClosed
	case gone(err, transfer):
		return disconnected(op, err)
	}
	return fmt.Errorf("device: %s: %w", op, err)
}

type overlapped struct {
	ov  windows.Overlapped
	buf []byte
	n   uint32
}

func newOverlapped(size int) (*overlapped, error) {
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	return &overlapped{ov: windows.Overlapped{HEvent: ev}, buf: make([]byte, size)}, nil
}

func (o *overlapped) free() {
	windows.CloseHandle(o.ov.HEvent)
}

func (o *overlapped) do(h windows.Handle, write bool, ms uint32, stop windows.Handle) (int, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	o.ov = windows.Overlapped{HEvent: o.ov.HEvent}
	var err error
	if write {
		err = windows.WriteFile(h, o.buf, &o.n, &o.ov)
	} else {
		err = windows.ReadFile(h, o.buf, &o.n, &o.ov)
	}
	if err != nil && err != windows.ERROR_IO_PENDING {
		return 0, err
	}
	ev, werr := windows.WaitForMultipleObjects([]windows.Handle{o.ov.HEvent, stop}, false, ms)
	var n uint32
	if werr == nil && ev == windows.WAIT_OBJECT_0 {
		if err := windows.GetOverlappedResult(h, &o.ov, &n, false); err != nil {
			return 0, err
		}
		return int(n), nil
	}
	if err := windows.CancelIoEx(h, &o.ov); err != nil && err != windows.ERROR_NOT_FOUND {
		windows.CancelIo(h)
	}
	err = windows.GetOverlappedResult(h, &o.ov, &n, true)
	switch {
	case err == nil:
		return int(n), nil
	case werr != nil:
		return 0, werr
	case err != windows.ERROR_OPERATION_ABORTED:
		return 0, err
	case ev == windows.WAIT_OBJECT_0+1:
		return 0, errStopped
	default:
		return 0, ErrTimeout
	}
}

type inputCollection struct {
	h    windows.Handle
	size int
}

func (d *winDevice) USBRelease() uint16 { return d.usbRelease }

type winDevice struct {
	usbRelease      uint16
	stream, feature windows.Handle
	featureLen      int
	inputs          []inputCollection

	streamIn, streamOut *overlapped
	inputOps            []*overlapped

	stop   windows.Handle
	ioMu   sync.Mutex
	closed atomic.Bool
	in     *inputQueue
	wg     sync.WaitGroup

	setFeature, getFeature func(h windows.Handle, buf []byte) error
}

func newWinDevice(stream, feature windows.Handle, featureLen int, inputs ...inputCollection) (*winDevice, error) {
	d := &winDevice{
		stream:     stream,
		feature:    feature,
		featureLen: featureLen,
		inputs:     inputs,
		in:         newInputQueue(),
		setFeature: hidSetFeature,
		getFeature: hidGetFeature,
	}
	if err := d.prepare(); err != nil {
		d.release()
		return nil, fmt.Errorf("device: %w", err)
	}
	for i, c := range d.inputs {
		d.wg.Add(1)
		h, op := c.h, d.inputOps[i]
		go func() { defer panics.Log(); d.readInput(h, op) }()
	}
	return d, nil
}

func (d *winDevice) prepare() error {
	var err error
	if d.stop, err = windows.CreateEvent(nil, 1, 0, nil); err != nil {
		return err
	}
	if d.streamIn, err = newOverlapped(streamReportLen); err != nil {
		return err
	}
	if d.streamOut, err = newOverlapped(streamReportLen); err != nil {
		return err
	}
	for _, c := range d.inputs {
		o, err := newOverlapped(c.size)
		if err != nil {
			return err
		}
		d.inputOps = append(d.inputOps, o)
	}
	return nil
}

func (d *winDevice) release() error {
	var first error
	closeHandle := func(h windows.Handle) {
		if h == 0 || h == windows.InvalidHandle {
			return
		}
		if err := windows.CloseHandle(h); err != nil && first == nil {
			first = err
		}
	}
	closeHandle(d.stream)
	closeHandle(d.feature)
	for _, c := range d.inputs {
		closeHandle(c.h)
	}
	for _, o := range append([]*overlapped{d.streamIn, d.streamOut}, d.inputOps...) {
		if o != nil {
			o.free()
		}
	}
	closeHandle(d.stop)
	return first
}

func (d *winDevice) readInput(h windows.Handle, o *overlapped) {
	defer d.wg.Done()
	for {
		n, err := o.do(h, false, windows.INFINITE, d.stop)
		if errors.Is(err, errStopped) {
			return
		}
		if err != nil {
			d.in.fail(ioErr("read input", err, true))
			return
		}
		r := append([]byte(nil), o.buf[:n]...)
		clear(o.buf)
		if isInputReport(r) && !d.in.put(r) {
			return
		}
	}
}

func (d *winDevice) lock() error {
	if d.closed.Load() {
		return ErrClosed
	}
	d.ioMu.Lock()
	if d.closed.Load() {
		d.ioMu.Unlock()
		return ErrClosed
	}
	return nil
}

func (d *winDevice) SetFeature(b []byte) error {
	if err := checkFeatureLen(len(b), d.featureLen); err != nil {
		return err
	}
	if err := d.lock(); err != nil {
		return err
	}
	defer d.ioMu.Unlock()
	if err := d.setFeature(d.feature, append([]byte(nil), b...)); err != nil {
		return ioErr(fmt.Sprintf("set feature report 0x%02x", b[0]), err, false)
	}
	return nil
}

func (d *winDevice) GetFeature(id byte, n int) ([]byte, error) {
	return d.readFeature(id, n, nil)
}

func (d *winDevice) readFeature(id byte, n int, trace *Trace) ([]byte, error) {
	if err := checkFeatureLen(n, d.featureLen); err != nil {
		return nil, err
	}
	if err := d.lock(); err != nil {
		return nil, err
	}
	defer d.ioMu.Unlock()
	return readFeature(id, n, d.featureLen, trace.featureReads(id, func(buf []byte) error {
		if err := d.getFeature(d.feature, buf); err != nil {
			return ioErr(fmt.Sprintf("get feature report 0x%02x", id), err, false)
		}
		return nil
	}))
}

func (d *winDevice) WriteStream(f [64]byte) error {
	if err := d.lock(); err != nil {
		return err
	}
	defer d.ioMu.Unlock()
	d.streamOut.buf[0] = 0
	copy(d.streamOut.buf[1:], f[:])
	n, err := d.streamOut.do(d.stream, true, uint32(millis(streamWriteTimeout, maxWaitMillis)), d.stop)
	if err != nil {
		return ioErr("write stream", err, true)
	}
	if n != streamReportLen {
		return fmt.Errorf("device: wrote %d of %d stream bytes", n, streamReportLen)
	}
	return nil
}

func (d *winDevice) ReadStream(timeout time.Duration) ([64]byte, error) {
	var f [64]byte
	if err := d.lock(); err != nil {
		return f, err
	}
	defer d.ioMu.Unlock()
	n, err := d.streamIn.do(d.stream, false, uint32(millis(timeout, maxWaitMillis)), d.stop)
	if err != nil {
		return f, ioErr("read stream", err, true)
	}
	if n != streamReportLen {
		return f, fmt.Errorf("device: stream report of %d bytes, want %d", n, streamReportLen)
	}
	copy(f[:], d.streamIn.buf[1:])
	return f, nil
}

func (d *winDevice) ReadInput(timeout time.Duration) ([]byte, error) {
	if d.closed.Load() {
		return nil, ErrClosed
	}
	return d.in.get(timeout)
}

func (d *winDevice) Close() error {
	if !d.closed.CompareAndSwap(false, true) {
		return ErrClosed
	}
	windows.SetEvent(d.stop)
	d.in.close()
	d.wg.Wait()
	d.ioMu.Lock()
	defer d.ioMu.Unlock()
	if err := d.release(); err != nil {
		return fmt.Errorf("device: close: %w", err)
	}
	return nil
}
