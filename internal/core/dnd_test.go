package core

import (
	"testing"
	"time"
)

func TestNextTime(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 11, 28, h, m, 0, 0, time.Local) }
	tests := []struct {
		name      string
		now, want time.Time
	}{
		{"before 07:00 means today", at(3, 0), at(7, 0)},
		{"exactly 07:00 means tomorrow", at(7, 0), at(7, 0).AddDate(0, 0, 1)},
		{"evening means tomorrow", at(22, 30), at(7, 0).AddDate(0, 0, 1)},
	}
	for _, tt := range tests {
		if got := NextTime(tt.now, 7, 0); !got.Equal(tt.want) {
			t.Errorf("%s: NextTime() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
