// Package assets embeds the application icons into the binary.
package assets

import (
	"embed"
	"fmt"
)

// AppIcon is the 512x512 application icon (window / taskbar / packaging).
//
//go:embed icon.png
var AppIcon []byte

//go:embed tray/*.png
var trayFS embed.FS

// TrayIcon returns the 128x128 PNG for a tray icon.
//
//	style: "color" (teal bell), "light" (white glyph) or "dark" (dark glyph)
//	state: "idle", "dnd" (Do Not Disturb, moon badge) or "error" (warning badge)
//
// The red unread dot is drawn on top at runtime (see internal/ui/badge.go).
func TrayIcon(style, state string) ([]byte, error) {
	data, err := trayFS.ReadFile("tray/" + style + "_" + state + ".png")
	if err != nil {
		return nil, fmt.Errorf("tray icon %s/%s: %w", style, state, err)
	}
	return data, nil
}
