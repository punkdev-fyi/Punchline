//go:build windows

package uvc

// Windows backend: DirectShow's IAMCameraControl, which the in-box USB Video
// Class driver (usbvideo.sys) maps onto the UVC Camera Terminal zoom control.
// Pure Go COM; no CGo. Every COM call runs on one dedicated, locked OS thread.

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modOle32    = windows.NewLazySystemDLL("ole32.dll")
	modOleAut32 = windows.NewLazySystemDLL("oleaut32.dll")
	modCfgMgr32 = windows.NewLazySystemDLL("cfgmgr32.dll")

	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
	procVariantClear     = modOleAut32.NewProc("VariantClear")
	procCMLocateDevNode  = modCfgMgr32.NewProc("CM_Locate_DevNodeW")
	procCMGetParent      = modCfgMgr32.NewProc("CM_Get_Parent")
	procCMGetDeviceID    = modCfgMgr32.NewProc("CM_Get_Device_IDW")

	clsidSystemDeviceEnum         = windows.GUID{Data1: 0x62BE5D10, Data2: 0x60EB, Data3: 0x11d0, Data4: [8]byte{0xBD, 0x3B, 0x00, 0xA0, 0xC9, 0x11, 0xCE, 0x86}}
	iidICreateDevEnum             = windows.GUID{Data1: 0x29840822, Data2: 0x5B84, Data3: 0x11D0, Data4: [8]byte{0xBD, 0x3B, 0x00, 0xA0, 0xC9, 0x11, 0xCE, 0x86}}
	clsidVideoInputDeviceCategory = windows.GUID{Data1: 0x860BB310, Data2: 0x5D01, Data3: 0x11d0, Data4: [8]byte{0xBD, 0x3B, 0x00, 0xA0, 0xC9, 0x11, 0xCE, 0x86}}
	iidIPropertyBag               = windows.GUID{Data1: 0x55272A00, Data2: 0x42CB, Data3: 0x11CE, Data4: [8]byte{0x81, 0x35, 0x00, 0xAA, 0x00, 0x4B, 0xB8, 0x51}}
	iidIBaseFilter                = windows.GUID{Data1: 0x56A86895, Data2: 0x0AD4, Data3: 0x11CE, Data4: [8]byte{0xB0, 0x3A, 0x00, 0x20, 0xAF, 0x0B, 0xA7, 0x70}}
	iidIAMCameraControl           = windows.GUID{Data1: 0xC6E13370, Data2: 0x30AC, Data3: 0x11d0, Data4: [8]byte{0xA1, 0x8C, 0x00, 0xA0, 0xC9, 0x11, 0x89, 0x56}}
)

const (
	resultOK            = 0
	sFalse              = 1
	coinitMultithreaded = 0x0
	clsctxInprocServer  = 0x1
	vtBSTR              = 8
	cameraControlZoom   = 3
	cameraControlManual = 0x2
	crSuccess           = 0
	cmLocateNormal      = 0
	maxDeviceIDLength   = 200

	// vtable indices
	vtQueryInterface        = 0
	vtRelease               = 2
	vtCreateClassEnumerator = 3 // ICreateDevEnum
	vtEnumNext              = 3 // IEnumMoniker
	vtBindToObject          = 8 // IMoniker
	vtBindToStorage         = 9 // IMoniker
	vtPropertyBagRead       = 3 // IPropertyBag
	vtCamGetRange           = 3 // IAMCameraControl
	vtCamSet                = 4
	vtCamGet                = 5
)

// HRESULTError reports a failed COM call.
type HRESULTError struct {
	Operation string
	Code      uint32
}

func (failure *HRESULTError) Error() string {
	return fmt.Sprintf("uvc: %s: HRESULT 0x%08X", failure.Operation, failure.Code)
}

func failed(result uintptr) bool { return int32(uint32(result)) < 0 }

func resultError(operation string, result uintptr) error {
	return &HRESULTError{Operation: operation, Code: uint32(result)}
}

// comCall invokes the method in a slot of a COM object.
//
//go:uintptrescapes
func comCall(object unsafe.Pointer, slot int, args ...uintptr) uintptr {
	methods := *(*unsafe.Pointer)(object)
	method := *(*uintptr)(unsafe.Add(methods, slot*int(unsafe.Sizeof(uintptr(0)))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(object))
	all = append(all, args...)
	result, _, _ := syscall.SyscallN(method, all...)
	return result
}

func release(object unsafe.Pointer) {
	if object != nil {
		comCall(object, vtRelease)
	}
}

// variant matches the 64-bit VARIANT layout (24 bytes).
type variant struct {
	variantType uint16
	_           [3]uint16
	Pointer0    unsafe.Pointer
	Pointer1    uintptr
}

// comThread runs functions on one OS thread initialised for COM.
type comThread struct {
	calls chan func()
	err   error
}

var (
	threadOnce sync.Once
	thread     *comThread
)

func getThread() *comThread {
	threadOnce.Do(func() {
		thread = &comThread{calls: make(chan func())}
		ready := make(chan struct{})
		go func() {
			runtime.LockOSThread()
			result, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
			if failed(result) {
				thread.err = resultError("CoInitializeEx", result)
			}
			close(ready)
			for action := range thread.calls {
				action()
			}
		}()
		<-ready
	})
	return thread
}

func (thread *comThread) onThread(action func() error) error {
	if thread.err != nil {
		return thread.err
	}
	done := make(chan error, 1)
	thread.calls <- func() { done <- action() }
	return <-done
}

type dshow struct{}

// System returns the DirectShow backend.
func System() Backend { return dshow{} }

func (dshow) Enumerate() ([]Node, error) {
	var nodes []Node
	err := getThread().onThread(func() error {
		return eachMoniker(func(moniker unsafe.Pointer) bool {
			name, path := monikerProps(moniker)
			if path == "" {
				return false // virtual cameras without a device path cannot be UVC
			}
			node := Node{Path: path, Name: name}
			if vendor, product, ok := parseUSBIDs(path); ok {
				node.VendorID, node.ProductID = vendor, product
			}
			node.StableID = stableID(node)
			nodes = append(nodes, node)
			return false
		})
	})
	SettleIdentities(nodes)
	return nodes, err
}

func (dshow) Open(path string) (Control, error) {
	opened := &control{}
	err := getThread().onThread(func() error {
		var filter unsafe.Pointer
		var bindErr error
		found := false
		err := eachMoniker(func(moniker unsafe.Pointer) bool {
			_, identity := monikerProps(moniker)
			if !strings.EqualFold(identity, path) {
				return false
			}
			found = true
			result := comCall(moniker, vtBindToObject, 0, 0,
				uintptr(unsafe.Pointer(&iidIBaseFilter)), uintptr(unsafe.Pointer(&filter)))
			if failed(result) {
				bindErr = resultError("IMoniker::BindToObject", result)
			}
			return true
		})
		if err != nil {
			return err
		}
		if !found {
			return ErrNotFound
		}
		if bindErr != nil {
			return bindErr
		}
		var cameraControl unsafe.Pointer
		result := comCall(filter, vtQueryInterface,
			uintptr(unsafe.Pointer(&iidIAMCameraControl)), uintptr(unsafe.Pointer(&cameraControl)))
		if failed(result) || cameraControl == nil {
			release(filter)
			return fmt.Errorf("%w (IAMCameraControl: 0x%08X)", ErrNoZoom, uint32(result))
		}
		opened.filter, opened.cameraControl = filter, cameraControl
		return nil
	})
	if err != nil {
		return nil, err
	}
	return opened, nil
}

// eachMoniker calls visit for each video input device moniker until visit
// returns true. Runs on the COM thread.
func eachMoniker(visit func(moniker unsafe.Pointer) bool) error {
	var deviceEnumerator unsafe.Pointer
	result, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidSystemDeviceEnum)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidICreateDevEnum)), uintptr(unsafe.Pointer(&deviceEnumerator)))
	if failed(result) {
		return resultError("CoCreateInstance(SystemDeviceEnum)", result)
	}
	defer release(deviceEnumerator)
	var enumerator unsafe.Pointer
	result = comCall(deviceEnumerator, vtCreateClassEnumerator,
		uintptr(unsafe.Pointer(&clsidVideoInputDeviceCategory)), uintptr(unsafe.Pointer(&enumerator)), 0)
	if failed(result) {
		return resultError("CreateClassEnumerator", result)
	}
	if result == sFalse || enumerator == nil {
		return nil // category empty
	}
	defer release(enumerator)
	for {
		var moniker unsafe.Pointer
		var fetched uint32
		result = comCall(enumerator, vtEnumNext, 1, uintptr(unsafe.Pointer(&moniker)), uintptr(unsafe.Pointer(&fetched)))
		if result != resultOK || fetched == 0 || moniker == nil {
			return nil
		}
		stop := visit(moniker)
		release(moniker)
		if stop {
			return nil
		}
	}
}

func monikerProps(moniker unsafe.Pointer) (name, path string) {
	var bag unsafe.Pointer
	result := comCall(moniker, vtBindToStorage, 0, 0,
		uintptr(unsafe.Pointer(&iidIPropertyBag)), uintptr(unsafe.Pointer(&bag)))
	if failed(result) || bag == nil {
		return "", ""
	}
	defer release(bag)
	return bagString(bag, "FriendlyName"), bagString(bag, "DevicePath")
}

func bagString(bag unsafe.Pointer, property string) string {
	text, err := windows.UTF16PtrFromString(property)
	if err != nil {
		return ""
	}
	variable := new(variant)
	result := comCall(bag, vtPropertyBagRead, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(variable)), 0)
	defer procVariantClear.Call(uintptr(unsafe.Pointer(variable)))
	if failed(result) || variable.variantType != vtBSTR || variable.Pointer0 == nil {
		return ""
	}
	return windows.UTF16PtrToString((*uint16)(variable.Pointer0))
}

// stableID derives a reconnect-stable identifier. For composite USB devices
// the DirectShow path names an interface (MI_xx) whose instance ID depends on
// the USB port; the parent device's instance ID carries the serial number
// when the device reports one.
func stableID(node Node) string {
	instance := instanceIDFromPath(node.Path)
	if node.VendorID == 0 && node.ProductID == 0 {
		return "path:" + strings.ToLower(instance)
	}
	id := instance
	if strings.Contains(strings.ToLower(instance), "&mi_") {
		if parent, ok := parentInstanceID(instance); ok {
			id = parent
		}
	}
	parts := strings.Split(id, `\`)
	last := parts[len(parts)-1]
	if last != "" && !strings.Contains(last, "&") {
		return node.USBID() + ":" + last // genuine serial number
	}
	return node.USBID() + "@" + strings.ToLower(instance)
}

// instanceIDFromPath converts \\?\usb#vid..#inst#{guid}\global into
// usb\vid..\inst.
func instanceIDFromPath(path string) string {
	identity := strings.TrimPrefix(path, `\\?\`)
	if start := strings.Index(identity, "#{"); start >= 0 {
		identity = identity[:start]
	}
	return strings.ReplaceAll(identity, "#", `\`)
}

func parentInstanceID(instance string) (string, bool) {
	text, err := windows.UTF16PtrFromString(instance)
	if err != nil {
		return "", false
	}
	var deviceNode, parent uint32
	if result, _, _ := procCMLocateDevNode.Call(uintptr(unsafe.Pointer(&deviceNode)), uintptr(unsafe.Pointer(text)), cmLocateNormal); result != crSuccess {
		return "", false
	}
	if result, _, _ := procCMGetParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(deviceNode), 0); result != crSuccess {
		return "", false
	}
	characters := make([]uint16, maxDeviceIDLength+1)
	if result, _, _ := procCMGetDeviceID.Call(uintptr(parent), uintptr(unsafe.Pointer(&characters[0])), uintptr(len(characters)), 0); result != crSuccess {
		return "", false
	}
	return windows.UTF16ToString(characters), true
}

type control struct {
	mutex         sync.Mutex
	filter        unsafe.Pointer
	cameraControl unsafe.Pointer
}

func (opened *control) ZoomRange() (Range, error) {
	var limits Range
	err := opened.call(func(cameraControl unsafe.Pointer) error {
		var lowest, highest, step, standard, flags int32
		result := comCall(cameraControl, vtCamGetRange, cameraControlZoom,
			uintptr(unsafe.Pointer(&lowest)), uintptr(unsafe.Pointer(&highest)), uintptr(unsafe.Pointer(&step)),
			uintptr(unsafe.Pointer(&standard)), uintptr(unsafe.Pointer(&flags)))
		if failed(result) {
			return fmt.Errorf("%w: %v", ErrNoZoom, resultError("IAMCameraControl::GetRange", result))
		}
		limits = Range{Min: lowest, Max: highest, Step: step, Default: standard}
		return nil
	})
	return limits, err
}

func (opened *control) Zoom() (int32, error) {
	var value int32
	err := opened.call(func(cameraControl unsafe.Pointer) error {
		var flags int32
		result := comCall(cameraControl, vtCamGet, cameraControlZoom, uintptr(unsafe.Pointer(&value)), uintptr(unsafe.Pointer(&flags)))
		if failed(result) {
			return resultError("IAMCameraControl::Get", result)
		}
		return nil
	})
	return value, err
}

func (opened *control) SetZoom(value int32) error {
	return opened.call(func(cameraControl unsafe.Pointer) error {
		result := comCall(cameraControl, vtCamSet, cameraControlZoom, uintptr(int64(value)), cameraControlManual)
		if failed(result) {
			return resultError("IAMCameraControl::Set", result)
		}
		return nil
	})
}

func (opened *control) Close() error {
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	if opened.cameraControl == nil {
		return nil
	}
	cameraControl, releaseMethod := opened.cameraControl, opened.filter
	opened.cameraControl, opened.filter = nil, nil
	return getThread().onThread(func() error {
		release(cameraControl)
		release(releaseMethod)
		return nil
	})
}

func (opened *control) call(action func(cameraControl unsafe.Pointer) error) error {
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	if opened.cameraControl == nil {
		return ErrClosed
	}
	cameraControl := opened.cameraControl
	return getThread().onThread(func() error { return action(cameraControl) })
}
