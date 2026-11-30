package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// DefaultPort is the port used when neither -port nor the port config
// setting is given.
const DefaultPort = 8888

// ErrInvalidPort is returned when a port is not an integer in 1-65535.
var ErrInvalidPort = errors.New("invalid port")

// portValue is a TCP port number in the range 1-65535. It implements
// flag.Value so the same validation applies to command-line flags and
// config file settings. It is not safe for concurrent use.
type portValue uint16

// String returns the port in decimal form.
func (p *portValue) String() string {
	if p == nil {
		return ""
	}
	return strconv.FormatUint(uint64(*p), 10)
}

// Set parses and validates s as a port number.
func (p *portValue) Set(s string) error {
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 16)
	if err != nil {
		return fmt.Errorf("%w %q: must be an integer between 1 and 65535: %w", ErrInvalidPort, s, err)
	}
	if n == 0 {
		return fmt.Errorf("%w %q: must be an integer between 1 and 65535", ErrInvalidPort, s)
	}
	*p = portValue(n)
	return nil
}
