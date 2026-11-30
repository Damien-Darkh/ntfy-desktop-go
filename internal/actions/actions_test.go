package actions

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParse(t *testing.T) {
	raw := `[{"action":"view","label":"Open","url":"https://example.com"},
	         {"action":"http","label":"Off","url":"https://x.test/y","method":"put","headers":{"A":"b"},"body":"hi"}]`
	got := Parse(raw)
	if len(got) != 2 {
		t.Fatalf("Parse() returned %d actions, want 2", len(got))
	}
	if got[0].EffectiveMethod() != "POST" {
		t.Errorf("default method = %q, want POST", got[0].EffectiveMethod())
	}
	if got[1].EffectiveMethod() != "PUT" {
		t.Errorf("method = %q, want PUT", got[1].EffectiveMethod())
	}
	if Parse("not json") != nil {
		t.Error("Parse() of invalid JSON should return nil")
	}
}

type seen struct{ method, header, body string }

func TestRun(t *testing.T) {
	ch := make(chan seen, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		ch <- seen{r.Method, r.Header.Get("X-Test"), string(b)}
	}))
	defer srv.Close()

	a := Action{Action: "http", URL: srv.URL, Method: "put",
		Headers: map[string]string{"X-Test": "1"}, Body: "payload"}
	if _, err := a.Run(context.Background()); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	got := <-ch
	if got.method != "PUT" || got.header != "1" || got.body != "payload" {
		t.Errorf("server saw %+v", got)
	}
}

func TestRunRejectsOtherSchemes(t *testing.T) {
	a := Action{Action: "http", URL: "file:///etc/passwd"}
	if _, err := a.Run(context.Background()); err == nil {
		t.Error("Run() accepted a file:// URL")
	}
}

func TestRunReportsServerErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()

	a := Action{Action: "http", URL: srv.URL}
	if _, err := a.Run(context.Background()); err == nil {
		t.Error("Run() should fail on a 500 response")
	}
}

func TestUsable(t *testing.T) {
	raw := `[{"action":"view","label":"A","url":"https://x.test"},
	         {"action":"broadcast","label":"B"},
	         {"action":"http","label":"C","url":"https://x.test/c"}]`
	got := Usable(raw)
	if len(got) != 2 || got[0].Label != "A" || got[1].Label != "C" {
		t.Errorf("Usable() = %+v, want the view and http actions only", got)
	}
	if Usable("[]") != nil {
		t.Error("Usable([]) should be empty")
	}
}
