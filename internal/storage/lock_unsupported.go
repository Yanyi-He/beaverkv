//go:build !linux && !darwin

package storage

import (
	"errors"
	"os"
)

func lockDirectory(string) (*os.File, error) {
	return nil, errors.New("durable storage supports Linux and macOS only")
}
func unlockDirectory(*os.File) error { return nil }
