//go:build !windows

package config

import (
	"context"
	"os/exec"
)

func oauthPythonCommand(ctx context.Context, path string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, path, args...)
}
