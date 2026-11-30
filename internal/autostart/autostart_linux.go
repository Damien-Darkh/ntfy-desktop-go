//go:build linux

package autostart

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Supported reports whether start at login can be configured on this system.
func Supported() bool { return true }

// entryPath is ~/.config/autostart/ntfy-desktop.desktop (or $XDG_CONFIG_HOME/...).
func entryPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "autostart", "ntfy-desktop.desktop"), nil
}

// quoteExec quotes a path for the Exec= line of a .desktop file. Inside double
// quotes the characters " ` $ must be escaped, and % is the field-code marker.
func quoteExec(path string) (string, error) {
	if strings.ContainsAny(path, "\\\n") {
		return "", fmt.Errorf("the path %q cannot be used in an autostart entry", path)
	}
	r := strings.NewReplacer(`"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`)
	return `"` + r.Replace(path) + `"`, nil
}

func entryContent(exe string) (string, error) {
	execPath, err := quoteExec(exe)
	if err != nil {
		return "", err
	}
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=ntfy Desktop\n" +
		"Comment=ntfy notification client\n" +
		"Exec=" + execPath + " " + Args + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n", nil
}

// Enabled reports whether an autostart entry for THIS binary exists.
func Enabled() (bool, error) {
	exe, err := executable()
	if err != nil {
		return false, err
	}
	want, err := entryContent(exe)
	if err != nil {
		return false, err
	}
	path, err := entryPath()
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return string(data) == want, nil
}

// Enable writes the autostart entry, replacing an older one that pointed
// somewhere else.
func Enable() error {
	exe, err := executable()
	if err != nil {
		return err
	}
	content, err := entryContent(exe)
	if err != nil {
		return err
	}
	path, err := entryPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// Disable removes the autostart entry. A missing entry is not an error.
func Disable() error {
	path, err := entryPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
