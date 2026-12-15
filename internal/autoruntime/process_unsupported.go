//go:build !windows && !linux

package autoruntime

import (
	"os"
	"os/exec"
)

func supported() error {
	return ErrUnsupportedPlatform
}

type processGuard struct{}

func openLockedRead(string) (*os.File, error) { return nil, supported() }

func startProcess(*exec.Cmd) (*processGuard, error) { return nil, supported() }
func (*processGuard) stop() error                   { return supported() }
func (*processGuard) alive() error                  { return supported() }
func listenerOwned(int, int) error                  { return supported() }
func systemEnvironment() ([]string, error)          { return nil, supported() }
func protectDirectory(string) error                 { return supported() }
