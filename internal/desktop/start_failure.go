package desktop

import "github.com/thescottbot/punchline/internal/product"

// startFailureText is the alert for a start that failed. Nothing else is on
// screen at that point, so it has to stand on its own.
func startFailureText(failure error) (title, text string) {
	return product.DisplayName + " could not start", failure.Error()
}
