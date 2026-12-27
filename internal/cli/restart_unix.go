//go:build unix

package cli

import (
	"fmt"
	"os"
	"syscall"
)

// Keep the same process under launchd, systemd or daemon.
func restartLinkz(path string) error {
	if err := syscall.Exec(path, os.Args, os.Environ()); err != nil {
		return fmt.Errorf("restart Linkz: %w", err)
	}
	return nil
}
