// Package ui holds the Fyne window and tray code.
package ui

import (
	"fmt"
	"log"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

// TrayHandlers are the actions the tray menu triggers.
type TrayHandlers struct {
	OnSettings    func()
	OnMarkAllRead func()
	OnToggleDND   func()
}

// Tray is the system tray icon with its menu.
//
// The icon shows one of four states: idle, unread (red dot), Do Not Disturb
// (moon badge) and problem (warning badge, for connection and authentication
// errors). A problem wins over Do Not Disturb, which wins over unread.
//
// On Linux it uses the StatusNotifier / AppIndicator protocol: KDE supports it
// natively, GNOME needs the AppIndicator extension (see README).
// All methods must be called on the UI goroutine (inside fyne.Do from others).
type Tray struct {
	app  fyne.App
	win  fyne.Window
	desk desktop.App // nil when the driver has no system tray

	icons *trayIconSet

	count   int
	dnd     bool
	dndText string // for example "until 15:30", may be empty
	problem string // status text while there is a connection problem

	handlers TrayHandlers
}

// SetupTray installs the tray icon in the given style ("color", "light",
// "dark"). If the app does not run under a desktop driver, the returned Tray
// does nothing.
func SetupTray(a fyne.App, w fyne.Window, h TrayHandlers, style string) *Tray {
	t := &Tray{app: a, win: w, handlers: h}

	desk, ok := a.(desktop.App)
	if !ok {
		return t
	}
	t.desk = desk
	t.loadIcons(style)
	t.apply()
	return t
}

func (t *Tray) loadIcons(style string) {
	icons, err := buildTrayIcons(style)
	if err != nil {
		log.Printf("tray icons: %v (using a built-in icon)", err)
		icons = fallbackTrayIcons()
	}
	t.icons = icons
}

// SetStyle switches between the color, light and dark icon sets.
func (t *Tray) SetStyle(style string) {
	if t.desk == nil {
		return
	}
	t.loadIcons(style)
	t.apply()
}

// SetUnread updates the badge and the menu when the unread count changes.
func (t *Tray) SetUnread(n int) {
	if t.desk == nil || n == t.count {
		return
	}
	t.count = n
	t.apply()
}

// SetDND updates the icon and the menu when Do Not Disturb changes. detail is
// shown next to it, for example "until 15:30".
func (t *Tray) SetDND(on bool, detail string) {
	if t.desk == nil || (on == t.dnd && detail == t.dndText) {
		return
	}
	t.dnd, t.dndText = on, detail
	t.apply()
}

// SetProblem shows a warning badge and the given text in the menu. An empty
// text clears the problem.
func (t *Tray) SetProblem(text string) {
	if t.desk == nil || text == t.problem {
		return
	}
	t.problem = text
	t.apply()
}

// apply rebuilds the menu and sets the icon for the current state.
func (t *Tray) apply() {
	icon := t.icons.idle
	switch {
	case t.problem != "":
		icon = t.icons.problem
	case t.dnd && t.count > 0:
		icon = t.icons.dndUnread
	case t.dnd:
		icon = t.icons.dnd
	case t.count > 0:
		icon = t.icons.idleUnread
	}

	var items []*fyne.MenuItem
	status := func(label string) {
		item := fyne.NewMenuItem(label, nil)
		item.Disabled = true
		items = append(items, item)
	}

	if t.problem != "" {
		status("⚠ " + t.problem)
	}
	if t.count > 0 {
		status(fmt.Sprintf("%d unread", t.count))
	} else {
		status("No unread messages")
	}
	dndLabel := "Turn on Do Not Disturb"
	if t.dnd {
		text := "Do Not Disturb is on"
		if t.dndText != "" {
			text = "Do Not Disturb (" + t.dndText + ")"
		}
		status(text)
		dndLabel = "Turn off Do Not Disturb"
	}

	items = append(items,
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Show window", func() {
			t.win.Show()
			t.win.RequestFocus()
		}),
		fyne.NewMenuItem("Mark all as read", func() {
			if t.handlers.OnMarkAllRead != nil {
				t.handlers.OnMarkAllRead()
			}
		}),
		fyne.NewMenuItem(dndLabel, func() {
			if t.handlers.OnToggleDND != nil {
				t.handlers.OnToggleDND()
			}
		}),
		fyne.NewMenuItem("Settings…", func() {
			if t.handlers.OnSettings != nil {
				t.handlers.OnSettings()
			}
		}),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Quit", func() {
			t.app.Quit()
		}),
	)

	t.desk.SetSystemTrayMenu(fyne.NewMenu("ntfy", items...))
	t.desk.SetSystemTrayIcon(icon)
}
