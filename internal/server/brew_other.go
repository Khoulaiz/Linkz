//go:build !darwin && !linux

package server

import (
	"context"
	"errors"
)

func upgradeHomebrew(context.Context, string) error {
	return errors.ErrUnsupported
}
