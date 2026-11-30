package config

import (
	"testing"
	"time"
)

func TestDNDActive(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.Local)
	tests := []struct {
		name string
		cfg  Config
		want bool
	}{
		{"off", Config{}, false},
		{"on, no end time", Config{DND: true}, true},
		{"on, end time in the future", Config{DND: true, DNDUntil: now.Add(time.Hour).Unix()}, true},
		{"on, end time passed", Config{DND: true, DNDUntil: now.Add(-time.Minute).Unix()}, false},
		{"off, stale end time", Config{DND: false, DNDUntil: now.Add(time.Hour).Unix()}, false},
	}
	for _, tt := range tests {
		if got := tt.cfg.DNDActive(now); got != tt.want {
			t.Errorf("%s: DNDActive() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestValidTrayStyle(t *testing.T) {
	for _, s := range []string{TrayColor, TrayLight, TrayDark} {
		if !ValidTrayStyle(s) {
			t.Errorf("ValidTrayStyle(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"", "blue", "COLOR"} {
		if ValidTrayStyle(s) {
			t.Errorf("ValidTrayStyle(%q) = true, want false", s)
		}
	}
}
