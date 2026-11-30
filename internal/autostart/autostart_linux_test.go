//go:build linux

package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuoteExec(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/opt/ntfy-desktop", `"/opt/ntfy-desktop"`},
		{"/opt/my apps/ntfy-desktop", `"/opt/my apps/ntfy-desktop"`},
		{"/opt/a$b/app", `"/opt/a\$b/app"`},
		{"/opt/100%/app", `"/opt/100%%/app"`},
	}
	for _, tt := range tests {
		got, err := quoteExec(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("quoteExec(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
	if _, err := quoteExec(`/opt/a\b`); err == nil {
		t.Error("quoteExec accepted a backslash")
	}
}

func TestEnableDisableRoundTrip(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgDir)

	old := executable
	executable = func() (string, error) { return "/opt/ntfy desktop/ntfy-desktop", nil }
	defer func() { executable = old }()

	if on, err := Enabled(); err != nil || on {
		t.Fatalf("Enabled() before = %v, %v; want false, nil", on, err)
	}
	if err := Enable(); err != nil {
		t.Fatalf("Enable() error: %v", err)
	}
	if on, err := Enabled(); err != nil || !on {
		t.Fatalf("Enabled() after Enable = %v, %v; want true, nil", on, err)
	}

	data, err := os.ReadFile(filepath.Join(cfgDir, "autostart", "ntfy-desktop.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `Exec="/opt/ntfy desktop/ntfy-desktop" -hidden`) {
		t.Errorf("unexpected entry:\n%s", data)
	}

	if err := Disable(); err != nil {
		t.Fatalf("Disable() error: %v", err)
	}
	if on, _ := Enabled(); on {
		t.Error("Enabled() is still true after Disable")
	}
	if err := Disable(); err != nil {
		t.Errorf("a second Disable() must not fail: %v", err)
	}
}
