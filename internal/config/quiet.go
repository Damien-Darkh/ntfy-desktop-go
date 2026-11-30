package config

import (
	"strings"
	"time"
)

// QuietHours silences desktop notifications during a daily time window.
type QuietHours struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"` // "HH:MM", 24-hour local time
	End     string `json:"end"`   // "HH:MM"; may be earlier than Start (window crosses midnight)
}

// defaults returns the settings used when no config file exists yet.
func defaults() Config {
	return Config{
		RetentionDays: DefaultRetentionDays,
		QuietHours:    QuietHours{Start: "22:00", End: "07:00"},
		TrayStyle:     TrayColor,
	}
}

// Tray icon styles: the bell in brand colors, or a single-color glyph for
// panels where the colored icon is hard to see.
const (
	TrayColor = "color" // teal bell
	TrayLight = "light" // white glyph, for dark panels
	TrayDark  = "dark"  // dark glyph, for light panels
)

// ValidTrayStyle reports whether s is one of the known tray icon styles.
func ValidTrayStyle(s string) bool {
	return s == TrayColor || s == TrayLight || s == TrayDark
}

// DNDActive reports whether Do Not Disturb is in effect at now. A timed pause
// (DNDUntil set) ends by itself when its time has passed.
func (c Config) DNDActive(now time.Time) bool {
	if !c.DND {
		return false
	}
	return c.DNDUntil == 0 || now.Unix() < c.DNDUntil
}

// parseClock turns "HH:MM" into minutes since midnight.
func parseClock(s string) (minutes int, ok bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// ValidClock reports whether s is a valid 24-hour "HH:MM" time.
func ValidClock(s string) bool {
	_, ok := parseClock(s)
	return ok
}

// Active reports whether now falls inside the quiet window. The start is
// included and the end is excluded. A window such as 22:00 to 07:00 crosses
// midnight. Disabled, invalid or empty (start == end) windows are never active.
func (q QuietHours) Active(now time.Time) bool {
	if !q.Enabled {
		return false
	}
	start, okStart := parseClock(q.Start)
	end, okEnd := parseClock(q.End)
	if !okStart || !okEnd || start == end {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	if start < end {
		return cur >= start && cur < end
	}
	return cur >= start || cur < end // window wraps past midnight
}
