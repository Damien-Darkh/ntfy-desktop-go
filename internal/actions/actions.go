// Package actions parses and runs the action buttons attached to ntfy messages.
package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Action is one button of a message. Action is the kind: "view" opens a URL,
// "http" sends an HTTP request. (Android-only kinds such as "broadcast" have
// no meaning on the desktop and are ignored by the UI.)
type Action struct {
	Action  string            `json:"action"`
	Label   string            `json:"label"`
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

// Parse reads the JSON array stored with a message. Bad input gives no actions.
func Parse(raw string) []Action {
	var list []Action
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	return list
}

// EffectiveMethod is the HTTP method to use; ntfy's default is POST.
func (a Action) EffectiveMethod() string {
	if m := strings.ToUpper(strings.TrimSpace(a.Method)); m != "" {
		return m
	}
	return http.MethodPost
}

// Run sends the request of an "http" action and returns the response status.
// Only http and https URLs are accepted. Any response outside 2xx is an error.
func (a Action) Run(ctx context.Context) (string, error) {
	u, err := url.Parse(a.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("unsupported action URL %q", a.URL)
	}

	req, err := http.NewRequestWithContext(ctx, a.EffectiveMethod(), a.URL, strings.NewReader(a.Body))
	if err != nil {
		return "", err
	}
	for k, v := range a.Headers {
		req.Header.Set(k, v)
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("the server answered %s", resp.Status)
	}
	return resp.Status, nil
}

// Usable returns the actions in the raw JSON array that the desktop app can
// run: "view" and "http". Other kinds are dropped.
func Usable(raw string) []Action {
	var out []Action
	for _, a := range Parse(raw) {
		if a.Action == "view" || a.Action == "http" {
			out = append(out, a)
		}
	}
	return out
}
