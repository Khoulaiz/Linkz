package cli

import (
	"fmt"
	"os"
)

func restartLinkz(path string) error {
	p, err := os.StartProcess(path, os.Args, &os.ProcAttr{Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}})
	if err != nil {
		return fmt.Errorf("restart Linkz: %w", err)
	}
	if err := p.Release(); err != nil {
		return fmt.Errorf("release Linkz process: %w", err)
	}
	return nil
}
