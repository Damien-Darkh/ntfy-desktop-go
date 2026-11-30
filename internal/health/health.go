// Package health reports whether the subscribed topics are reachable.
//
// The ntfy client library only logs connection and authentication problems.
// To show them in the window and in the tray, the Monitor asks every topic
// now and then ("poll" with a since time of now, which returns at once) and
// condenses the answers into one Status. It is a probe next to the live
// stream, not a view into it: it tells you whether the server can be reached
// and accepts your credentials.
package health

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/Damien-Darkh/ntfy-desktop-go/internal/config"
)

// State is the overall connection state.
type State int

const (
	Idle         State = iota // no topics configured
	Connected                 // every topic answered and accepted the credentials
	Reconnecting              // a server could not be reached or answered with an error
	AuthError                 // a server rejected the credentials (401 or 403)
)

// Status is what the UI shows, for example "Connected · 3 topics".
type Status struct {
	State State
	Text  string
}

// Healthy reports whether nothing needs the user's attention.
func (s Status) Healthy() bool { return s.State == Idle || s.State == Connected }

// Probe checks every subscription once and returns the combined status.
// Authentication problems are reported before network problems.
func Probe(ctx context.Context, client *http.Client, subs []config.Subscription) Status {
	if len(subs) == 0 {
		return Status{State: Idle, Text: "No topics yet"}
	}
	authText, downText := "", ""
	for _, s := range subs {
		code, err := probeOne(ctx, client, s)
		switch {
		case err == nil && (code == http.StatusUnauthorized || code == http.StatusForbidden):
			if authText == "" {
				authText = fmt.Sprintf("Auth error on %s (%d)", s.Topic, code)
			}
		case err != nil || code >= 500:
			if downText == "" {
				downText = fmt.Sprintf("Reconnecting (%s)…", hostOf(s.Server))
			}
		}
	}
	switch {
	case authText != "":
		return Status{State: AuthError, Text: authText}
	case downText != "":
		return Status{State: Reconnecting, Text: downText}
	}
	noun := "topics"
	if len(subs) == 1 {
		noun = "topic"
	}
	return Status{State: Connected, Text: fmt.Sprintf("Connected · %d %s", len(subs), noun)}
}

func probeOne(ctx context.Context, client *http.Client, s config.Subscription) (int, error) {
	target := s.URL() + "/json?poll=1&since=" + strconv.FormatInt(time.Now().Unix(), 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err
	}
	switch {
	case s.Token != "":
		req.Header.Set("Authorization", "Bearer "+s.Token)
	case s.Username != "":
		req.SetBasicAuth(s.Username, s.Password)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, nil
}

func hostOf(server string) string {
	if u, err := url.Parse(server); err == nil && u.Host != "" {
		return u.Host
	}
	return server
}

// Monitor runs Probe in the background and reports every change of status.
type Monitor struct {
	onChange func(Status)
	client   *http.Client
	interval time.Duration // between checks while everything is fine
	retry    time.Duration // between checks while a server is unreachable

	mu   sync.Mutex
	subs []config.Subscription
	last Status
	seen bool

	kick chan struct{}
	done chan struct{}
}

// NewMonitor creates a Monitor. onChange is called from the monitor's own
// goroutine, so it must hand UI work over with fyne.Do.
func NewMonitor(onChange func(Status)) *Monitor {
	return &Monitor{
		onChange: onChange,
		client:   &http.Client{Timeout: 8 * time.Second},
		interval: 30 * time.Second,
		retry:    10 * time.Second,
		kick:     make(chan struct{}, 1),
		done:     make(chan struct{}),
	}
}

// SetSubscriptions replaces the topics to watch and triggers a check at once.
func (m *Monitor) SetSubscriptions(subs []config.Subscription) {
	m.mu.Lock()
	m.subs = append([]config.Subscription(nil), subs...)
	m.mu.Unlock()
	select {
	case m.kick <- struct{}{}:
	default: // a check is already queued
	}
}

// Stop ends Run. Call it at most once.
func (m *Monitor) Stop() { close(m.done) }

// Run checks now and then until Stop. Start it in a goroutine.
func (m *Monitor) Run() {
	for {
		st := m.check()
		wait := m.interval
		if st.State == Reconnecting {
			wait = m.retry
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-m.kick:
			timer.Stop()
		case <-m.done:
			timer.Stop()
			return
		}
	}
}

func (m *Monitor) check() Status {
	m.mu.Lock()
	subs := append([]config.Subscription(nil), m.subs...)
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st := Probe(ctx, m.client, subs)

	m.mu.Lock()
	changed := !m.seen || st != m.last
	m.last, m.seen = st, true
	m.mu.Unlock()

	if changed && m.onChange != nil {
		m.onChange(st)
	}
	return st
}
