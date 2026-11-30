package ui

import (
	"testing"
	"time"

	"github.com/Damien-Darkh/ntfy-desktop-go/internal/store"
)

func TestDayGroup(t *testing.T) {
	now := time.Date(2026, 11, 28, 15, 0, 0, 0, time.Local)
	tests := []struct {
		name string
		at   time.Time
		want string
	}{
		{"this morning", time.Date(2026, 11, 28, 9, 30, 0, 0, time.Local), "Today"},
		{"just now", now, "Today"},
		{"yesterday evening", time.Date(2026, 11, 27, 23, 0, 0, 0, time.Local), "Yesterday"},
		{"two days ago", time.Date(2026, 11, 26, 12, 0, 0, 0, time.Local), "Earlier"},
		{"last year", time.Date(2025, 11, 28, 12, 0, 0, 0, time.Local), "Earlier"},
	}
	for _, tt := range tests {
		if got := dayGroup(tt.at.Unix(), now); got != tt.want {
			t.Errorf("%s: dayGroup() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestBuildEntries(t *testing.T) {
	now := time.Date(2026, 11, 28, 15, 0, 0, 0, time.Local)
	msgs := []store.Message{
		{ID: "a", Timestamp: now.Add(-time.Hour).Unix()},
		{ID: "b", Timestamp: now.Add(-2 * time.Hour).Unix()},
		{ID: "c", Timestamp: time.Date(2026, 11, 27, 20, 0, 0, 0, time.Local).Unix()},
		{ID: "d", Timestamp: time.Date(2026, 11, 20, 20, 0, 0, 0, time.Local).Unix()},
	}
	got := buildEntries(msgs, now)

	want := []listEntry{
		{header: "Today", msg: -1}, {msg: 0}, {msg: 1},
		{header: "Yesterday", msg: -1}, {msg: 2},
		{header: "Earlier", msg: -1}, {msg: 3},
	}
	if len(got) != len(want) {
		t.Fatalf("buildEntries() gave %d entries, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if len(buildEntries(nil, now)) != 0 {
		t.Error("no messages should give no entries")
	}
}
