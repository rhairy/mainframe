package ui

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// editorCommand builds the command that opens path in the user's editor.
// It tries the configured editor, then $VISUAL and $EDITOR, then a
// platform default.
func editorCommand(configured, path string) (*exec.Cmd, error) {
	for _, candidate := range []string{configured, os.Getenv("VISUAL"), os.Getenv("EDITOR")} {
		if fields := strings.Fields(candidate); len(fields) > 0 {
			return exec.Command(fields[0], append(fields[1:], path)...), nil
		}
	}
	defaults := []string{"nano", "vim", "vi"}
	if runtime.GOOS == "windows" {
		defaults = []string{"notepad"}
	}
	for _, name := range defaults {
		if p, err := exec.LookPath(name); err == nil {
			return exec.Command(p, path), nil
		}
	}
	return nil, errors.New("no editor found: set $EDITOR or add \"editor\" to the config file")
}
