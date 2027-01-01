//go:build darwin || windows

package uvc

import "testing"

// What a platform's backend claims must match what its controls can do, or an
// action is offered that cannot work (DCU-016).
func TestVendorControlClaimMatchesTheControls(t *testing.T) {
	claimed := false
	if backend, ok := System().(VendorControlBackend); ok {
		claimed = backend.SupportsVendorControls()
	}
	var platformControl Control = &control{}
	_, inspects := platformControl.(Inspector)
	_, writes := platformControl.(ExtensionWriter)
	if able := inspects && writes; claimed != able {
		t.Fatalf("backend claims vendor controls: %v; its controls support them: %v", claimed, able)
	}
}
