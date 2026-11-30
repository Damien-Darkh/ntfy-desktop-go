package core

import (
	"fmt"
	"time"

	"github.com/Damien-Darkh/ntfy-desktop-go/internal/store"
)

// Notification is the text of one desktop notification.
type Notification struct {
	Title string
	Body  string
}

// Coalescer keeps a burst of messages (for example after waking from sleep)
// from producing a burst of desktop notifications.
//
// In every time window the first Limit messages notify one by one. Further
// messages in the same window are held and, when the window ends, shown as ONE
// summary such as "12 new messages across 3 topics". Urgent (priority 5)
// messages are never held.
//
// A Coalescer is not safe for concurrent use: call Add and the function passed
// to After on the same goroutine (the UI goroutine).
type Coalescer struct {
	Window time.Duration // length of a burst window
	Limit  int           // notifications shown individually per window

	send  func(Notification)
	after func(d time.Duration, f func())

	windowStart time.Time
	shown       int
	held        []store.Message
	armed       bool
}

// NewCoalescer creates a Coalescer with a 2 second window and a limit of 3.
// send shows a notification. after must call f once, after d, on the same
// goroutine that calls Add.
func NewCoalescer(send func(Notification), after func(d time.Duration, f func())) *Coalescer {
	return &Coalescer{Window: 2 * time.Second, Limit: 3, send: send, after: after}
}

// Add offers a message that should produce a notification.
func (c *Coalescer) Add(m store.Message, now time.Time) {
	if m.Priority >= UrgentPriority {
		c.send(single(m))
		return
	}
	if c.windowStart.IsZero() || now.Sub(c.windowStart) >= c.Window {
		c.flush() // anything still held belongs to the previous window
		c.windowStart = now
		c.shown = 0
	}
	if c.shown < c.Limit {
		c.shown++
		c.send(single(m))
		return
	}
	c.held = append(c.held, m)
	if !c.armed {
		c.armed = true
		c.after(c.windowStart.Add(c.Window).Sub(now), c.windowEnded)
	}
}

// windowEnded runs when the window of a burst is over.
func (c *Coalescer) windowEnded() {
	c.armed = false
	c.flush()
	c.windowStart = time.Time{} // the next message starts a fresh window
}

// flush shows what is held: one notification for a single message, otherwise
// one summary.
func (c *Coalescer) flush() {
	if len(c.held) == 0 {
		return
	}
	held := c.held
	c.held = nil
	if len(held) == 1 {
		c.send(single(held[0]))
		return
	}
	c.send(summary(held))
}

func single(m store.Message) Notification {
	title := m.Title
	if title == "" {
		title = m.Topic
	}
	return Notification{Title: title, Body: m.Body}
}

func summary(msgs []store.Message) Notification {
	topics := make(map[string]bool)
	var only string
	for _, m := range msgs {
		topics[m.Topic] = true
		only = m.Topic
	}
	title := fmt.Sprintf("%d new messages across %d topics", len(msgs), len(topics))
	if len(topics) == 1 {
		title = fmt.Sprintf("%d new messages in %s", len(msgs), only)
	}
	return Notification{Title: title, Body: "Open ntfy Desktop to read them."}
}
