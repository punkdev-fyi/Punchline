// Package uvcfake is an in-memory uvc.Backend for tests of adapters and
// camera models.
package uvcfake

import (
	"fmt"
	"sync"

	"github.com/thescottbot/punchline/internal/uvc"
)

// Backend serves Nodes; every node reports Range. Sets records every raw
// zoom value written, across all controls. Extensions and XU give every
// control vendor extension units: XU maps {unit, selector} to the
// control's current bytes (its length is the control's GET_LEN).
type Backend struct {
	mu         sync.Mutex
	Nodes      []uvc.Node
	Range      uvc.Range
	Extensions []uvc.Extension
	XU         map[[2]uint8][]byte
	// WithoutVendorControls stands in for a platform whose backend cannot
	// reach vendor controls.
	WithoutVendorControls bool
	sets                  []int32
	writes                [][]byte
	opened                []string
}

// SupportsVendorControls implements uvc.VendorControlBackend.
func (b *Backend) SupportsVendorControls() bool { return !b.WithoutVendorControls }

func (b *Backend) Enumerate() ([]uvc.Node, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	nodes := append([]uvc.Node(nil), b.Nodes...)
	uvc.SettleIdentities(nodes)
	return nodes, nil
}

func (b *Backend) Open(path string) (uvc.Control, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, n := range b.Nodes {
		if n.Path == path {
			b.opened = append(b.opened, path)
			return &control{b: b, cur: b.Range.Default}, nil
		}
	}
	return nil, uvc.ErrNotFound
}

// SetNodes replaces the connected devices, as plugging and unplugging does.
func (b *Backend) SetNodes(nodes ...uvc.Node) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Nodes = nodes
}

// Opened returns the path of every device opened so far, in order.
func (b *Backend) Opened() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.opened...)
}

// Sets returns the raw values written so far.
func (b *Backend) Sets() []int32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]int32(nil), b.sets...)
}

// Writes returns every extension unit write, in order.
func (b *Backend) Writes() [][]byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([][]byte(nil), b.writes...)
}

type control struct {
	b   *Backend
	cur int32
}

func (c *control) ZoomRange() (uvc.Range, error) { return c.b.Range, nil }
func (c *control) Zoom() (int32, error)          { return c.cur, nil }
func (c *control) SetZoom(v int32) error {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	c.cur = v
	c.b.sets = append(c.b.sets, v)
	return nil
}
func (c *control) Close() error { return nil }

// Controls implements uvc.Inspector.
func (c *control) Controls() (uvc.Controls, error) {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	return uvc.Controls{Extensions: append([]uvc.Extension(nil), c.b.Extensions...)}, nil
}

// Read implements uvc.Inspector for extension unit controls.
func (c *control) Read(unit, selector uint8, req uvc.Request, n int) ([]byte, error) {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	v, ok := c.b.XU[[2]uint8{unit, selector}]
	if !ok {
		return nil, fmt.Errorf("uvcfake: no control %d/%d", unit, selector)
	}
	switch req {
	case uvc.GetLen:
		return []byte{byte(len(v)), byte(len(v) >> 8)}, nil
	case uvc.GetCur:
		if n > len(v) {
			n = len(v)
		}
		return append([]byte(nil), v[:n]...), nil
	}
	return nil, fmt.Errorf("uvcfake: request 0x%02x not faked", uint8(req))
}

// Write implements uvc.ExtensionWriter, enforcing the exact length.
func (c *control) Write(unit, selector uint8, data []byte) error {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	v, ok := c.b.XU[[2]uint8{unit, selector}]
	if !ok {
		return fmt.Errorf("uvcfake: no control %d/%d", unit, selector)
	}
	if len(data) != len(v) {
		return fmt.Errorf("uvcfake: write of %d bytes to a %d-byte control", len(data), len(v))
	}
	c.b.XU[[2]uint8{unit, selector}] = append([]byte(nil), data...)
	c.b.writes = append(c.b.writes, append([]byte(nil), data...))
	return nil
}
