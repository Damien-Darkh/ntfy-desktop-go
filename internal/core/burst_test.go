package core

import (
	"strings"
	"testing"
	"time"

	"github.com/Damien-Darkh/ntfy-desktop-go/internal/store"
)

type fixture struct {
	sent    []Notification
	pending []func()
	c       *Coalescer
}

func newFixture() *fixture {
	f := &fixture{}
	f.c = NewCoalescer(
		func(n Notification) { f.sent = append(f.sent, n) },
		func(d time.Duration, fn func()) { f.pending = append(f.pending, fn) },
	)
	return f
}

func msg(topic string, priority int) store.Message {
	return store.Message{Topic: topic, Title: "t-" + topic, Body: "body", Priority: priority}
}

func TestCoalescerSummarizesABurst(t *testing.T) {
	f := newFixture()
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	for i := 0; i < 3; i++ { // the first three notify one by one
		f.c.Add(msg("a", 3), t0.Add(time.Duration(i)*100*time.Millisecond))
	}
	if len(f.sent) != 3 {
		t.Fatalf("sent %d notifications, want 3", len(f.sent))
	}

	for i := 0; i < 4; i++ { // the next four are held
		f.c.Add(msg("b", 3), t0.Add(500*time.Millisecond))
	}
	f.c.Add(msg("c", 3), t0.Add(600*time.Millisecond))
	if len(f.sent) != 3 {
		t.Fatalf("held messages were sent early: %d notifications", len(f.sent))
	}
	if len(f.pending) != 1 {
		t.Fatalf("scheduled %d timers, want exactly 1", len(f.pending))
	}

	f.c.Add(msg("a", 5), t0.Add(700*time.Millisecond)) // urgent is never held
	if len(f.sent) != 4 {
		t.Fatalf("urgent message was held: %d notifications", len(f.sent))
	}

	f.pending[0]() // the window ends
	if len(f.sent) != 5 {
		t.Fatalf("expected one summary, got %d notifications in total", len(f.sent))
	}
	got := f.sent[4].Title
	if !strings.Contains(got, "5 new messages across 2 topics") {
		t.Errorf("summary title = %q", got)
	}
}

func TestCoalescerSingleHeldMessageIsNotSummarized(t *testing.T) {
	f := newFixture()
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 4; i++ {
		f.c.Add(msg("a", 3), t0)
	}
	f.pending[0]()
	if len(f.sent) != 4 || f.sent[3].Title != "t-a" {
		t.Errorf("a single held message should show normally, got %+v", f.sent)
	}
}

func TestCoalescerNewWindowResets(t *testing.T) {
	f := newFixture()
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		f.c.Add(msg("a", 3), t0)
	}
	f.c.Add(msg("a", 3), t0.Add(3*time.Second)) // well after the window
	if len(f.sent) != 4 || len(f.pending) != 0 {
		t.Errorf("a message in a new window must notify at once: sent=%d pending=%d", len(f.sent), len(f.pending))
	}
}
