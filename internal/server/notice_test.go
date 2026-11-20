package server

import (
	"strings"
	"testing"

	"yard/internal/config"
)

func TestPortNotices(t *testing.T) {
	withPort := config.Server{Name: "args", Args: []string{"-port", "{port}"}}
	withEnv := config.Server{Name: "env", Env: []string{"PORT={port}"}}
	withAddr := config.Server{Name: "addr", Args: []string{"-listen={addr}"}}
	noPort := config.Server{Name: "noport", Args: []string{"-base", "{base}"}}
	disabled := config.Server{Name: "off", Disabled: true}

	got := portNotices(nil, []config.Server{withPort, withEnv, withAddr, noPort, disabled})
	if len(got) != 1 || !strings.HasPrefix(got[0], "noport: ") || !strings.Contains(got[0], "YARD_PORT") {
		t.Errorf("new servers: %q", got)
	}

	// Unchanged: no notice again on the next save.
	if got := portNotices([]config.Server{noPort}, []config.Server{noPort}); len(got) != 0 {
		t.Errorf("unchanged server: %q", got)
	}
	// Changed, or enabled again: noticed again.
	changed := noPort
	changed.Args = []string{"-base", "{path}"}
	if got := portNotices([]config.Server{noPort}, []config.Server{changed}); len(got) != 1 {
		t.Errorf("changed server: %q", got)
	}
	enabled := disabled
	enabled.Disabled = false
	if got := portNotices([]config.Server{disabled}, []config.Server{enabled}); len(got) != 1 {
		t.Errorf("enabled server: %q", got)
	}
}
