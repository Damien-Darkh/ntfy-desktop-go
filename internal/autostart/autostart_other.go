//go:build !linux && !windows

package autostart

import "errors"

var errUnsupported = errors.New("start at login is not supported on this system yet")

// Supported reports whether start at login can be configured on this system.
func Supported() bool { return false }

// Enabled always reports false on unsupported systems.
func Enabled() (bool, error) { return false, nil }

// Enable is not available on this system.
func Enable() error { return errUnsupported }

// Disable is not available on this system.
func Disable() error { return errUnsupported }
