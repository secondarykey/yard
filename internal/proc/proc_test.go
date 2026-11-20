package proc

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"yard/internal/config"
)

func TestNotFoundHint(t *testing.T) {
	dir := t.TempDir()
	name := "yard-test-not-in-path.exe"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, lookErr := exec.LookPath(name)
	if !errors.Is(lookErr, exec.ErrNotFound) {
		t.Fatalf("%s should not be in PATH: %v", name, lookErr)
	}

	// In dir: the hint names the file and the command to write.
	err := notFoundHint(lookErr, config.Server{Command: name, Dir: dir})
	if !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("hint should keep ErrNotFound: %v", err)
	}
	if msg := err.Error(); !strings.Contains(msg, filepath.Join(dir, name)) || !strings.Contains(msg, `command = "./`+name+`"`) {
		t.Errorf("hint = %q", msg)
	}

	// Not in dir: the error is unchanged.
	if err := notFoundHint(lookErr, config.Server{Command: name, Dir: t.TempDir()}); err != lookErr {
		t.Errorf("no file in dir should leave the error as is: %v", err)
	}
	// With a separator it was never a PATH lookup.
	if err := notFoundHint(lookErr, config.Server{Command: "./" + name, Dir: dir}); err != lookErr {
		t.Errorf("a path should leave the error as is: %v", err)
	}
}
