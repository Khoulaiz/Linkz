//go:build darwin || linux

package server

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

func upgradeHomebrew(ctx context.Context, brew string) error {
	if err := exec.CommandContext(ctx, brew, "update").Run(); err != nil {
		return fmt.Errorf("brew update: %w", err)
	}

	// The cask restarts Linkz. Keep the upgrade outside the LaunchAgent's
	// process group or the systemd user service's cgroup so it can finish.
	var cmd *exec.Cmd
	if runtime.GOOS == "linux" && os.Getenv("INVOCATION_ID") != "" {
		cmd = exec.CommandContext(ctx, "/usr/bin/systemd-run", "--user", "--wait", "--collect", "--property=RuntimeMaxSec=900", brew, "upgrade", "--cask", "linkz")
	} else {
		cmd = exec.CommandContext(ctx, brew, "upgrade", "--cask", "linkz")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("brew upgrade --cask linkz: %w", err)
	}
	return nil
}
