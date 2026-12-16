package config

import (
	"context"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// The detached sync daemon has no console to inherit. Keep both the Python
// version probe and the helper windowless without changing their stdio.
func oauthPythonCommand(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}
