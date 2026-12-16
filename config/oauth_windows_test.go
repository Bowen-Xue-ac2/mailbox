package config

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestOAuthPythonNoConsole(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	// Check the creation flag even on machines without a Python installation.
	cmd := oauthPythonCommand(ctx, "python", "-V")
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatal("OAuth Python must start without a console")
	}

	path, err := exec.LookPath("python")
	if err != nil || !probePython(ctx, path, nil) {
		t.Skip("no working python executable")
	}
	// Exercise the same selection and output pipes as a background token request.
	const check = "import ctypes, sys; print(ctypes.windll.kernel32.GetConsoleWindow()); print('progress', file=sys.stderr)"
	cmd, err = OAuthCommand(ctx, "-I", "-S", "-c", check)
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) != "0" || strings.TrimSpace(stderr.String()) != "progress" {
		t.Fatalf("console handle = %q, stderr = %q, error = %v", out, stderr.String(), err)
	}
}
