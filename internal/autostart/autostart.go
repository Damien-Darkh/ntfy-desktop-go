// Package autostart registers the app to start when the user logs in.
//
//   - Linux:   a .desktop file in the XDG autostart folder
//   - Windows: a value under HKCU\Software\Microsoft\Windows\CurrentVersion\Run
//
// The entry always points at the binary that is running now and passes
// -hidden, so the app starts minimized to the tray. The operating system's own
// entry is the source of truth; nothing is stored in config.json.
package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Args is passed to the app at login.
const Args = "-hidden"

// executable returns the absolute path of the running binary. It is a variable
// so tests can replace it.
var executable = findExecutable

func findExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	// `go run` builds a throw-away binary in the temp folder; registering it
	// would leave a dead entry behind.
	if strings.HasPrefix(strings.ToLower(exe), strings.ToLower(os.TempDir())) {
		return "", errors.New("this looks like a temporary build (go run); start the built or installed app and try again")
	}
	return exe, nil
}
