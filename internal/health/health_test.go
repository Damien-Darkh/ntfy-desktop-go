package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Damien-Darkh/ntfy-desktop-go/internal/config"
)

func testClient() *http.Client { return &http.Client{Timeout: 2 * time.Second} }

func TestProbeNoTopics(t *testing.T) {
	st := Probe(context.Background(), testClient(), nil)
	if st.State != Idle || !st.Healthy() {
		t.Errorf("Probe(no topics) = %+v, want Idle", st)
	}
}

func TestProbeConnected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	subs := []config.Subscription{{Server: srv.URL, Topic: "alerts"}, {Server: srv.URL, Topic: "backups"}}
	st := Probe(context.Background(), testClient(), subs)
	if st.State != Connected || st.Text != "Connected · 2 topics" {
		t.Errorf("Probe() = %+v, want Connected · 2 topics", st)
	}
	st = Probe(context.Background(), testClient(), subs[:1])
	if st.Text != "Connected · 1 topic" {
		t.Errorf("Probe() text = %q, want a singular noun", st.Text)
	}
}

func TestProbeAuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			http.Error(w, "nope", http.StatusUnauthorized)
			return
		}
	}))
	defer srv.Close()

	subs := []config.Subscription{
		{Server: srv.URL, Topic: "fine", Token: "good"},
		{Server: srv.URL, Topic: "secret", Token: "bad"},
	}
	st := Probe(context.Background(), testClient(), subs)
	if st.State != AuthError || st.Text != "Auth error on secret (401)" || st.Healthy() {
		t.Errorf("Probe() = %+v, want an auth error on secret", st)
	}
}

func TestProbeSendsBasicAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "anna" || p != "pw" {
			http.Error(w, "nope", http.StatusForbidden)
		}
	}))
	defer srv.Close()

	good := []config.Subscription{{Server: srv.URL, Topic: "t", Username: "anna", Password: "pw"}}
	if st := Probe(context.Background(), testClient(), good); st.State != Connected {
		t.Errorf("correct credentials gave %+v", st)
	}
	bad := []config.Subscription{{Server: srv.URL, Topic: "t", Username: "anna", Password: "wrong"}}
	if st := Probe(context.Background(), testClient(), bad); st.State != AuthError || !strings.Contains(st.Text, "403") {
		t.Errorf("wrong credentials gave %+v", st)
	}
}

func TestProbeUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	addr := srv.URL
	srv.Close() // nothing is listening any more

	st := Probe(context.Background(), testClient(), []config.Subscription{{Server: addr, Topic: "x"}})
	if st.State != Reconnecting || !strings.HasPrefix(st.Text, "Reconnecting (") {
		t.Errorf("Probe() = %+v, want Reconnecting", st)
	}
}

func TestProbeServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	st := Probe(context.Background(), testClient(), []config.Subscription{{Server: srv.URL, Topic: "x"}})
	if st.State != Reconnecting {
		t.Errorf("Probe() = %+v, want Reconnecting for a 500", st)
	}
}
