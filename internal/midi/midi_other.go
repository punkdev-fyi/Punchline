//go:build !darwin

package midi

// Client is not yet implemented on this platform (Windows: winmm, planned).
type Client struct{}

func Open(onEvent func(Event), onChange func([]Source)) (*Client, error) {
	return nil, ErrUnsupportedPlatform
}
func (client *Client) Refresh() bool     { return false }
func (client *Client) Sources() []Source { return nil }
func (client *Client) Close() error      { return nil }
func RunLoop()                           {}
