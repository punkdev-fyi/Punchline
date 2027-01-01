// Package uvcfake is an in-memory uvc.Backend for tests of adapters and
// camera models.
package uvcfake

import (
	"fmt"
	"sync"

	"github.com/thescottbot/punchline/internal/uvc"
)

// Backend serves Nodes; every node reports Range. Sets records every raw
// zoom value written, across all controls. Extensions and VendorControls give every
// control vendor extension units: VendorControls maps {unit, selector} to the
// control's current bytes (its length is the control's GET_LEN).
type Backend struct {
	mutex          sync.Mutex
	Nodes          []uvc.Node
	Range          uvc.Range
	Extensions     []uvc.Extension
	VendorControls map[[2]uint8][]byte
	// WithoutVendorControls stands in for a platform whose backend cannot
	// reach vendor controls.
	WithoutVendorControls bool
	sets                  []int32
	writes                [][]byte
	opened                []string
}

// SupportsVendorControls implements uvc.VendorControlBackend.
func (backend *Backend) SupportsVendorControls() bool { return !backend.WithoutVendorControls }

func (backend *Backend) Enumerate() ([]uvc.Node, error) {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	nodes := append([]uvc.Node(nil), backend.Nodes...)
	uvc.SettleIdentities(nodes)
	return nodes, nil
}

func (backend *Backend) Open(path string) (uvc.Control, error) {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	for _, node := range backend.Nodes {
		if node.Path == path {
			backend.opened = append(backend.opened, path)
			return &control{backend: backend, current: backend.Range.Default}, nil
		}
	}
	return nil, uvc.ErrNotFound
}

// SetNodes replaces the connected devices, as plugging and unplugging does.
func (backend *Backend) SetNodes(nodes ...uvc.Node) {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	backend.Nodes = nodes
}

// Opened returns the path of every device opened so far, in order.
func (backend *Backend) Opened() []string {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	return append([]string(nil), backend.opened...)
}

// Sets returns the raw values written so far.
func (backend *Backend) Sets() []int32 {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	return append([]int32(nil), backend.sets...)
}

// Writes returns every extension unit write, in order.
func (backend *Backend) Writes() [][]byte {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	return append([][]byte(nil), backend.writes...)
}

type control struct {
	backend *Backend
	current int32
}

func (opened *control) ZoomRange() (uvc.Range, error) { return opened.backend.Range, nil }
func (opened *control) Zoom() (int32, error)          { return opened.current, nil }
func (opened *control) SetZoom(value int32) error {
	opened.backend.mutex.Lock()
	defer opened.backend.mutex.Unlock()
	opened.current = value
	opened.backend.sets = append(opened.backend.sets, value)
	return nil
}
func (opened *control) Close() error { return nil }

// Controls implements uvc.Inspector.
func (opened *control) Controls() (uvc.Controls, error) {
	opened.backend.mutex.Lock()
	defer opened.backend.mutex.Unlock()
	return uvc.Controls{Extensions: append([]uvc.Extension(nil), opened.backend.Extensions...)}, nil
}

// Read implements uvc.Inspector for extension unit controls.
func (opened *control) Read(unit, selector uint8, request uvc.Request, count int) ([]byte, error) {
	opened.backend.mutex.Lock()
	defer opened.backend.mutex.Unlock()
	value, ok := opened.backend.VendorControls[[2]uint8{unit, selector}]
	if !ok {
		return nil, fmt.Errorf("uvcfake: no control %d/%d", unit, selector)
	}
	switch request {
	case uvc.GetLen:
		return []byte{byte(len(value)), byte(len(value) >> 8)}, nil
	case uvc.GetCur:
		if count > len(value) {
			count = len(value)
		}
		return append([]byte(nil), value[:count]...), nil
	}
	return nil, fmt.Errorf("uvcfake: request 0x%02x not faked", uint8(request))
}

// Write implements uvc.ExtensionWriter, enforcing the exact length.
func (opened *control) Write(unit, selector uint8, content []byte) error {
	opened.backend.mutex.Lock()
	defer opened.backend.mutex.Unlock()
	value, ok := opened.backend.VendorControls[[2]uint8{unit, selector}]
	if !ok {
		return fmt.Errorf("uvcfake: no control %d/%d", unit, selector)
	}
	if len(content) != len(value) {
		return fmt.Errorf("uvcfake: write of %d bytes to a %d-byte control", len(content), len(value))
	}
	opened.backend.VendorControls[[2]uint8{unit, selector}] = append([]byte(nil), content...)
	opened.backend.writes = append(opened.backend.writes, append([]byte(nil), content...))
	return nil
}
