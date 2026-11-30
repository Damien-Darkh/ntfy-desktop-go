package core

import (
	"testing"
	"time"

	"github.com/Damien-Darkh/ntfy-desktop-go/internal/config"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/store"
)

func TestShouldNotify(t *testing.T) {
	now := time.Date(2026, 11, 25, 23, 0, 0, 0, time.Local) // inside the quiet window below
	quiet := config.QuietHours{Enabled: true, Start: "22:00", End: "07:00"}
	pausedUntilLater := config.Config{DND: true, DNDUntil: now.Add(time.Hour).Unix()}
	pauseOver := config.Config{DND: true, DNDUntil: now.Add(-time.Minute).Unix()}

	tests := []struct {
		name     string
		priority int
		cfg      config.Config
		want     bool
	}{
		{"normal message, nothing active", 3, config.Config{}, true},
		{"DND silences a normal message", 3, config.Config{DND: true}, false},
		{"DND silences priority 4", 4, config.Config{DND: true}, false},
		{"DND does not silence urgent", 5, config.Config{DND: true}, true},
		{"quiet hours silence a normal message", 3, config.Config{QuietHours: quiet}, false},
		{"quiet hours do not silence urgent", 5, config.Config{QuietHours: quiet}, true},
		{"a running timed pause silences", 3, pausedUntilLater, false},
		{"a running timed pause does not silence urgent", 5, pausedUntilLater, true},
		{"a finished timed pause no longer silences", 3, pauseOver, true},
	}
	for _, tt := range tests {
		m := store.Message{Priority: tt.priority}
		if got := ShouldNotify(m, tt.cfg, now); got != tt.want {
			t.Errorf("%s: ShouldNotify() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
