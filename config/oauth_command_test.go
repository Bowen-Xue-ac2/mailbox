package config

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestWindowsOAuthCommand(t *testing.T) {
	for _, tc := range []struct {
		name      string
		available []string
		works     string
		want      []string
	}{
		{"installed Python before Store alias", []string{"python", "python3"}, "python", []string{"python"}},
		{"fallback after broken alias", []string{"python", "py"}, "py", []string{"py", "-3"}},
		{"python3 only", []string{"python3"}, "python3", []string{"python3"}},
		{"only broken aliases", []string{"python", "python3"}, "", nil},
		{"no Python", nil, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, action := range []string{"auth", "token", "revoke"} {
				args := []string{"oauth.py", action, "user@example.invalid"}
				lookup := func(name string) (string, error) {
					if !slices.Contains(tc.available, name) {
						return "", exec.ErrNotFound
					}
					return name, nil
				}
				probe := func(_ context.Context, path string, prefix []string) bool {
					if path == "py" && !slices.Equal(prefix, []string{"-3"}) || path != "py" && len(prefix) != 0 {
						t.Fatal("unexpected probe arguments")
					}
					return path == tc.works
				}
				cmd, err := windowsOAuthCommand(t.Context(), args, lookup, probe)
				if tc.want == nil {
					if cmd != nil || err == nil || !strings.Contains(err.Error(), "Python 3") {
						t.Fatal("missing setup error")
					}
					continue
				}
				if err != nil || !slices.Equal(cmd.Args, slices.Concat(tc.want, args)) {
					t.Fatalf("unexpected command for %s: %v", action, err)
				}
			}
		})
	}
}

func TestWindowsOAuthCommandCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := windowsOAuthCommand(ctx, nil, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
