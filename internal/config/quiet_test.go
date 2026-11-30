package config

import (
	"testing"
	"time"
)

func at(hour, minute int) time.Time {
	return time.Date(2026, 11, 25, hour, minute, 0, 0, time.Local)
}

func TestQuietHoursActive(t *testing.T) {
	overnight := QuietHours{Enabled: true, Start: "22:00", End: "07:00"}
	daytime := QuietHours{Enabled: true, Start: "09:00", End: "17:00"}

	tests := []struct {
		name string
		q    QuietHours
		now  time.Time
		want bool
	}{
		{"overnight: late evening", overnight, at(23, 30), true},
		{"overnight: after midnight", overnight, at(3, 0), true},
		{"overnight: start is included", overnight, at(22, 0), true},
		{"overnight: end is excluded", overnight, at(7, 0), false},
		{"overnight: midday", overnight, at(12, 0), false},
		{"daytime: inside", daytime, at(12, 0), true},
		{"daytime: outside", daytime, at(18, 0), false},
		{"disabled", QuietHours{Enabled: false, Start: "22:00", End: "07:00"}, at(23, 0), false},
		{"start equals end", QuietHours{Enabled: true, Start: "08:00", End: "08:00"}, at(8, 0), false},
		{"invalid time", QuietHours{Enabled: true, Start: "late", End: "07:00"}, at(23, 0), false},
	}
	for _, tt := range tests {
		if got := tt.q.Active(tt.now); got != tt.want {
			t.Errorf("%s: Active() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestValidClock(t *testing.T) {
	for _, s := range []string{"00:00", "7:05", "23:59"} {
		if !ValidClock(s) {
			t.Errorf("ValidClock(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"", "24:00", "12:60", "noon", "7"} {
		if ValidClock(s) {
			t.Errorf("ValidClock(%q) = true, want false", s)
		}
	}
}
