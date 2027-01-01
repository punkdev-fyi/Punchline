//go:build darwin

package uvc

// macOS backend: UVC class requests sent on the device's default control
// pipe through the IOKit USB device user client (IOUSBLib), as nf/logicam
// does. Control requests need neither USBDeviceOpen nor an interface claim,
// so they work while another application (Teams, Discord) streams video.
//
// The Video Control interface number and camera terminal ID come from the
// configuration descriptor, parsed in desc.go.

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <stdlib.h>
#include <string.h>
#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/IOKitLib.h>
#include <IOKit/IOCFPlugIn.h>
#include <IOKit/usb/IOUSBLib.h>

typedef struct {
	uint64_t entry;
	uint16_t vendor, product;
	uint32_t location;
	char name[128];
	char serial[128];
} pl_node;

typedef IOUSBDeviceInterface182 **pl_device;

static int pl_number(io_service_t service, const char *key, int64_t *number) {
	CFStringRef name = CFStringCreateWithCString(NULL, key, kCFStringEncodingUTF8);
	CFTypeRef property = IORegistryEntryCreateCFProperty(service, name, kCFAllocatorDefault, 0);
	CFRelease(name);
	if (!property) return 0;
	int isNumber = CFGetTypeID(property) == CFNumberGetTypeID() && CFNumberGetValue((CFNumberRef)property, kCFNumberSInt64Type, number);
	CFRelease(property);
	return isNumber;
}

static void pl_text(io_service_t service, const char *key, char *text, size_t size) {
	text[0] = 0;
	CFStringRef name = CFStringCreateWithCString(NULL, key, kCFStringEncodingUTF8);
	CFTypeRef property = IORegistryEntryCreateCFProperty(service, name, kCFAllocatorDefault, 0);
	CFRelease(name);
	if (!property) return;
	if (CFGetTypeID(property) == CFStringGetTypeID()) CFStringGetCString((CFStringRef)property, text, size, kCFStringEncodingUTF8);
	CFRelease(property);
}

// pl_has_vc reports whether a USB device has a Video Control interface,
// from its interface children's registry properties (no device I/O).
static int pl_has_vc(io_service_t device) {
	io_iterator_t children;
	if (IORegistryEntryGetChildIterator(device, kIOServicePlane, &children) != KERN_SUCCESS) return 0;
	int found = 0;
	io_service_t child;
	while (!found && (child = IOIteratorNext(children))) {
		int64_t class = -1, subclass = -1;
		if (pl_number(child, "bInterfaceClass", &class) && pl_number(child, "bInterfaceSubClass", &subclass) && class == 0x0e && subclass == 0x01)
			found = 1;
		IOObjectRelease(child);
	}
	IOObjectRelease(children);
	return found;
}

// pl_enumerate fills nodes with USB devices that have a Video Control
// interface. Returns a kern_return_t.
static int pl_enumerate(pl_node *nodes, int capacity, int *count) {
	*count = 0;
	io_iterator_t services;
	kern_return_t result = IOServiceGetMatchingServices(kIOMainPortDefault, IOServiceMatching("IOUSBHostDevice"), &services);
	if (result != KERN_SUCCESS) return result;
	io_service_t service;
	while ((service = IOIteratorNext(services))) {
		if (*count < capacity && pl_has_vc(service)) {
			pl_node *node = &nodes[*count];
			memset(node, 0, sizeof *node);
			int64_t number = 0;
			IORegistryEntryGetRegistryEntryID(service, &node->entry);
			if (pl_number(service, "idVendor", &number)) node->vendor = (uint16_t)number;
			if (pl_number(service, "idProduct", &number)) node->product = (uint16_t)number;
			if (pl_number(service, "locationID", &number)) node->location = (uint32_t)number;
			pl_text(service, "USB Product Name", node->name, sizeof node->name);
			pl_text(service, "USB Serial Number", node->serial, sizeof node->serial);
			(*count)++;
		}
		IOObjectRelease(service);
	}
	IOObjectRelease(services);
	return KERN_SUCCESS;
}

static int pl_open(uint64_t entry, pl_device *opened) {
	*opened = NULL;
	io_service_t service = IOServiceGetMatchingService(kIOMainPortDefault, IORegistryEntryIDMatching(entry));
	if (!service) return kIOReturnNoDevice;
	IOCFPlugInInterface **plugIn = NULL;
	SInt32 score;
	kern_return_t result = IOCreatePlugInInterfaceForService(service, kIOUSBDeviceUserClientTypeID, kIOCFPlugInInterfaceID, &plugIn, &score);
	IOObjectRelease(service);
	if (result != KERN_SUCCESS) return result;
	if (!plugIn) return kIOReturnError;
	pl_device device = NULL;
	HRESULT queried = (*plugIn)->QueryInterface(plugIn, CFUUIDGetUUIDBytes(kIOUSBDeviceInterfaceID182), (LPVOID *)&device);
	IODestroyPlugInInterface(plugIn);
	if (queried || !device) return kIOReturnUnsupported;
	*opened = device;
	return KERN_SUCCESS;
}

// pl_config copies configuration descriptor 0 into memory. *length is its
// size on entry and the descriptor's total length on return.
static int pl_config(pl_device device, void *memory, int *length) {
	IOUSBConfigurationDescriptorPtr descriptor = NULL;
	IOReturn result = (*device)->GetConfigurationDescriptorPtr(device, 0, &descriptor);
	if (result != kIOReturnSuccess) return result;
	if (!descriptor) return kIOReturnError;
	int total = USBToHostWord(descriptor->wTotalLength);
	int copied = total < *length ? total : *length;
	memcpy(memory, descriptor, copied);
	*length = copied;
	return kIOReturnSuccess;
}

static int pl_request(pl_device device, uint8_t type, uint8_t code, uint16_t value, uint16_t index, void *memory, uint16_t length, uint32_t *transferred) {
	IOUSBDevRequestTO request;
	memset(&request, 0, sizeof request);
	request.bmRequestType = type;
	request.bRequest = code;
	request.wValue = value;
	request.wIndex = index;
	request.wLength = length;
	request.pData = memory;
	request.noDataTimeout = 1000;
	request.completionTimeout = 1000;
	IOReturn result = (*device)->DeviceRequestTO(device, &request);
	*transferred = request.wLenDone;
	return result;
}

static void pl_close(pl_device device) {
	if (device) (*device)->Release(device);
}
*/
import "C"

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unsafe"
)

// IOReturnError reports a failed IOKit call.
type IOReturnError struct {
	Operation string
	Code      uint32
}

var ioReturnNames = map[uint32]string{
	0xe00002bc: "kIOReturnError",
	0xe00002c0: "kIOReturnNoDevice",
	0xe00002c2: "kIOReturnBadArgument",
	0xe00002c5: "kIOReturnExclusiveAccess",
	0xe00002c7: "kIOReturnUnsupported",
	0xe00002d5: "kIOReturnNotOpen",
	0xe00002d6: "kIOReturnTimeout",
	0xe00002eb: "kIOReturnAborted",
	0xe00002ed: "kIOReturnNotResponding",
	0xe000404f: "kIOUSBPipeStalled",
	0xe0004051: "kIOUSBTransactionTimeout",
}

func (failure *IOReturnError) Error() string {
	if name, ok := ioReturnNames[failure.Code]; ok {
		return fmt.Sprintf("uvc: %s: %s (0x%08x)", failure.Operation, name, failure.Code)
	}
	return fmt.Sprintf("uvc: %s: IOReturn 0x%08x", failure.Operation, failure.Code)
}

func ioError(operation string, result C.int) error {
	if result == 0 {
		return nil
	}
	return &IOReturnError{Operation: operation, Code: uint32(result)}
}

const (
	maxNodes        = 64
	ioReturnAborted = 0xe00002eb
)

type iokit struct{}

// SupportsVendorControls implements VendorControlBackend.
func (iokit) SupportsVendorControls() bool { return true }

// System returns the IOKit backend.
func System() Backend { return iokit{} }

// Node paths are "iokit:<registry entry ID hex>:<VC interface number>". The
// entry ID changes when the device is re-attached; StableID does not.

func (iokit) Enumerate() ([]Node, error) {
	var raw [maxNodes]C.pl_node
	var count C.int
	if err := ioError("IOServiceGetMatchingServices", C.pl_enumerate(&raw[0], maxNodes, &count)); err != nil {
		return nil, err
	}
	var nodes []Node
	for i := 0; i < int(count); i++ {
		found := &raw[i]
		base := Node{
			Name:      C.GoString(&found.name[0]),
			VendorID:  uint16(found.vendor),
			ProductID: uint16(found.product),
		}
		if base.Name == "" {
			base.Name = "USB camera " + base.USBID()
		}
		if serial := strings.TrimSpace(C.GoString(&found.serial[0])); serial != "" {
			base.StableID = base.USBID() + ":" + serial
		} else {
			base.StableID = fmt.Sprintf("%s@loc%08x", base.USBID(), uint32(found.location))
		}
		entry := uint64(found.entry)
		functions, err := videoFunctions(entry)
		if err != nil || len(functions) == 0 {
			// List it anyway so diagnostics show it; Open reports the error.
			node := base
			node.Path = fmt.Sprintf("iokit:%x:-", entry)
			nodes = append(nodes, node)
			continue
		}
		for _, function := range functions {
			node := base
			node.Path = fmt.Sprintf("iokit:%x:%d", entry, function.Interface)
			if len(functions) > 1 {
				node.Name = fmt.Sprintf("%s (interface %d)", base.Name, function.Interface)
				node.StableID = fmt.Sprintf("%s#%d", base.StableID, function.Interface)
			}
			nodes = append(nodes, node)
		}
	}
	SettleIdentities(nodes)
	return nodes, nil
}

func videoFunctions(entry uint64) ([]videoFunction, error) {
	device, err := openDevice(entry)
	if err != nil {
		return nil, err
	}
	defer C.pl_close(device)
	descriptor, err := readConfig(device)
	if err != nil {
		return nil, err
	}
	return parseVideoControl(descriptor), nil
}

func openDevice(entry uint64) (C.pl_device, error) {
	var device C.pl_device
	if err := ioError("open USB device", C.pl_open(C.uint64_t(entry), &device)); err != nil {
		return nil, err
	}
	return device, nil
}

// readConfig returns the device's configuration descriptor (cached by the
// USB stack; no bus traffic).
func readConfig(device C.pl_device) ([]byte, error) {
	memory := C.malloc(65535)
	defer C.free(memory)
	length := C.int(65535)
	if err := ioError("GetConfigurationDescriptorPtr", C.pl_config(device, memory, &length)); err != nil {
		return nil, err
	}
	return C.GoBytes(memory, length), nil
}

func parsePath(path string) (entry uint64, interfaceNumber int, err error) {
	parts := strings.Split(path, ":")
	if len(parts) != 3 || parts[0] != "iokit" {
		return 0, 0, fmt.Errorf("%w: bad path %q", ErrNotFound, path)
	}
	if entry, err = strconv.ParseUint(parts[1], 16, 64); err != nil {
		return 0, 0, fmt.Errorf("%w: bad path %q", ErrNotFound, path)
	}
	if parts[2] == "-" {
		return entry, -1, nil
	}
	if interfaceNumber, err = strconv.Atoi(parts[2]); err != nil {
		return 0, 0, fmt.Errorf("%w: bad path %q", ErrNotFound, path)
	}
	return entry, interfaceNumber, nil
}

func (iokit) Open(path string) (Control, error) {
	entry, interfaceNumber, err := parsePath(path)
	if err != nil {
		return nil, err
	}
	device, err := openDevice(entry)
	if err != nil {
		if failure, ok := err.(*IOReturnError); ok && failure.Code == 0xe00002c0 {
			return nil, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		return nil, err
	}
	descriptor, err := readConfig(device)
	if err != nil {
		C.pl_close(device)
		return nil, err
	}
	for _, function := range parseVideoControl(descriptor) {
		if int(function.Interface) != interfaceNumber {
			continue
		}
		return &control{device: device, function: function, descriptor: descriptor}, nil
	}
	C.pl_close(device)
	return nil, fmt.Errorf("%w: no Video Control interface %d", ErrNoZoom, interfaceNumber)
}

type control struct {
	mutex      sync.Mutex
	device     C.pl_device
	function   videoFunction
	descriptor []byte         // configuration descriptor, for Controls
	memory     unsafe.Pointer // C memory for request data
}

// Controls lists everything this camera's Video Control interface
// advertises (Inspector).
func (opened *control) Controls() (Controls, error) {
	for _, advertised := range parseControls(opened.descriptor) {
		if advertised.Interface == opened.function.Interface {
			return advertised, nil
		}
	}
	return Controls{}, fmt.Errorf("uvc: no Video Control interface %d", opened.function.Interface)
}

// Write issues SET_CUR for a control of the given unit (ExtensionWriter).
// The data must be exactly the control's GET_LEN.
func (opened *control) Write(unit, selector uint8, content []byte) error {
	length, err := opened.Read(unit, selector, GetLen, 2)
	if err != nil {
		return fmt.Errorf("uvc: GET_LEN before write: %w", err)
	}
	if len(length) < 2 || int(uint16(length[0])|uint16(length[1])<<8) != len(content) {
		return fmt.Errorf("uvc: refusing write of %d bytes to unit %d selector 0x%02x (GET_LEN % x)", len(content), unit, selector, length)
	}
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	if opened.device == nil {
		return ErrClosed
	}
	memory := C.malloc(C.size_t(len(content)))
	defer C.free(memory)
	copy(unsafe.Slice((*byte)(memory), len(content)), content)
	var done C.uint32_t
	index := C.uint16_t(uint16(unit)<<8 | uint16(opened.function.Interface))
	result := C.pl_request(opened.device, reqTypeClassIfOut, uvcSetCur, C.uint16_t(uint16(selector)<<8), index, memory, C.uint16_t(len(content)), &done)
	return ioError(fmt.Sprintf("SET_CUR unit %d selector 0x%02x", unit, selector), result)
}

// Read issues a class GET request (GET_CUR, GET_MIN, ...) for a control of
// the given unit and returns up to length bytes (Inspector). It never sets
// anything: other request codes are refused.
func (opened *control) Read(unit, selector uint8, request Request, count int) ([]byte, error) {
	if request&0x80 == 0 {
		return nil, fmt.Errorf("uvc: request 0x%02x is not a GET", uint8(request))
	}
	if count < 1 || count > 4096 {
		return nil, fmt.Errorf("uvc: bad length %d", count)
	}
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	if opened.device == nil {
		return nil, ErrClosed
	}
	memory := C.malloc(C.size_t(count))
	defer C.free(memory)
	var done C.uint32_t
	index := C.uint16_t(uint16(unit)<<8 | uint16(opened.function.Interface))
	result := C.pl_request(opened.device, reqTypeClassIfIn, C.uint8_t(request), C.uint16_t(uint16(selector)<<8), index, memory, C.uint16_t(count), &done)
	if err := ioError(fmt.Sprintf("GET 0x%02x unit %d selector 0x%02x", uint8(request), unit, selector), result); err != nil {
		return nil, err
	}
	return C.GoBytes(memory, C.int(done)), nil
}

func (opened *control) index() C.uint16_t {
	return C.uint16_t(uint16(opened.function.TerminalID)<<8 | uint16(opened.function.Interface))
}

// get issues a zoom GET_xxx request. Callers hold the mutex.
func (opened *control) request(code uint8, operation string) (int32, error) {
	if opened.device == nil {
		return 0, ErrClosed
	}
	if !opened.function.HasCamera || !opened.function.Zoom {
		return 0, ErrNoZoom
	}
	if opened.memory == nil {
		opened.memory = C.malloc(zoomAbsoluteLength)
	}
	var done C.uint32_t
	result := C.pl_request(opened.device, reqTypeClassIfIn, C.uint8_t(code), ctZoomAbsolute<<8, opened.index(), opened.memory, zoomAbsoluteLength, &done)
	if uint32(result) == ioReturnAborted {
		// Seen once on the Link 2 Pro reading back straight after a SET_CUR;
		// a second attempt succeeds.
		result = C.pl_request(opened.device, reqTypeClassIfIn, C.uint8_t(code), ctZoomAbsolute<<8, opened.index(), opened.memory, zoomAbsoluteLength, &done)
	}
	if err := ioError(operation, result); err != nil {
		return 0, err
	}
	if done != zoomAbsoluteLength {
		return 0, fmt.Errorf("uvc: %s: short read (%d bytes)", operation, done)
	}
	value := C.GoBytes(opened.memory, zoomAbsoluteLength)
	return int32(uint16(value[0]) | uint16(value[1])<<8), nil
}

func (opened *control) ZoomRange() (Range, error) {
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	var limits Range
	var err error
	if limits.Min, err = opened.request(uvcGetMin, "GET_MIN zoom"); err != nil {
		return Range{}, wrapNoZoom(err)
	}
	if limits.Max, err = opened.request(uvcGetMax, "GET_MAX zoom"); err != nil {
		return Range{}, wrapNoZoom(err)
	}
	if limits.Step, err = opened.request(uvcGetRes, "GET_RES zoom"); err != nil {
		limits.Step = 1
	}
	if limits.Default, err = opened.request(uvcGetDef, "GET_DEF zoom"); err != nil {
		limits.Default = limits.Min
	}
	return limits, nil
}

func wrapNoZoom(err error) error {
	if err == ErrNoZoom || err == ErrClosed {
		return err
	}
	return fmt.Errorf("%w: %v", ErrNoZoom, err)
}

func (opened *control) Zoom() (int32, error) {
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	return opened.request(uvcGetCur, "GET_CUR zoom")
}

func (opened *control) SetZoom(value int32) error {
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	if opened.device == nil {
		return ErrClosed
	}
	if !opened.function.HasCamera || !opened.function.Zoom {
		return ErrNoZoom
	}
	if value < 0 {
		value = 0
	} else if value > 0xffff {
		value = 0xffff
	}
	if opened.memory == nil {
		opened.memory = C.malloc(zoomAbsoluteLength)
	}
	encoded := (*[zoomAbsoluteLength]byte)(opened.memory)
	encoded[0], encoded[1] = byte(value), byte(value>>8)
	var done C.uint32_t
	result := C.pl_request(opened.device, reqTypeClassIfOut, uvcSetCur, ctZoomAbsolute<<8, opened.index(), opened.memory, zoomAbsoluteLength, &done)
	return ioError("SET_CUR zoom", result)
}

func (opened *control) Close() error {
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	if opened.device == nil {
		return nil
	}
	C.pl_close(opened.device)
	opened.device = nil
	if opened.memory != nil {
		C.free(opened.memory)
		opened.memory = nil
	}
	return nil
}
