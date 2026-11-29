//go:build !windows

package main

import (
	"context"
	"errors"
)

func platformMirror(context.Context, mirrorCrop, func()) error {
	return errors.New("start screen mirroring from the Windows companion")
}
