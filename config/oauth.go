package config

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed oauth_script.py
var embeddedOAuthScript []byte

// IsOAuth2 returns true if the account uses OAuth2 authentication.
func (a *Account) IsOAuth2() bool {
	return a.AuthMethod == "oauth2"
}

// OAuthScriptPath returns the path to the OAuth2 Python helper script.
// The script is embedded in the binary and extracted to ~/.config/matcha/oauth/
// on first use, and replaced whenever it differs from the embedded version.
func OAuthScriptPath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}

	scriptDir := filepath.Join(dir, "oauth")
	scriptPath := filepath.Join(scriptDir, "oauth.py")

	if err := os.MkdirAll(scriptDir, 0700); err != nil {
		return "", fmt.Errorf("could not create oauth directory: %w", err)
	}

	// This runs on every token request, possibly while another request is
	// executing the script, so don't touch a script that is already current.
	if current, err := os.ReadFile(scriptPath); err == nil && bytes.Equal(current, embeddedOAuthScript) {
		return scriptPath, nil
	}
	if err := writeOAuthScript(scriptPath); err != nil {
		return "", fmt.Errorf("could not extract oauth script: %w", err)
	}

	return scriptPath, nil
}

// writeOAuthScript installs the embedded script at path atomically. Truncating
// the file in place would let a concurrent python3 read it empty, exit 0 and
// print no token.
func writeOAuthScript(path string) error {
	if err := writeFileAtomic(path, embeddedOAuthScript, 0700); err != nil {
		return err
	}
	return os.Chmod(path, 0700) // #nosec G302 -- ensure stale non-executable script becomes executable
}

// GetOAuth2Token retrieves a fresh OAuth2 access token for the account by
// invoking the Python helper script. The script handles token refresh
// automatically. The subprocess is killed after 30 seconds to prevent hangs.
func GetOAuth2Token(email string) (string, error) {
	script, err := OAuthScriptPath()
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd, err := OAuthCommand(ctx, script, "token", email)
	if err != nil {
		return "", err
	}

	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	out, err := cmd.Output()
	if err != nil {
		if stderrBuf.Len() > 0 {
			return "", fmt.Errorf("oauth2 token retrieval failed: %w: %s", err, strings.TrimSpace(stderrBuf.String()))
		}
		return "", fmt.Errorf("oauth2 token retrieval failed: %w", err)
	}

	token := strings.TrimSpace(string(out))
	if token == "" {
		return "", fmt.Errorf("oauth2: empty access token returned")
	}

	return token, nil
}

// RunOAuth2Flow launches the OAuth2 authorization flow by invoking the Python
// helper script. It opens the user's browser for authorization.
// provider should be "gmail" or "outlook". If empty, the script auto-detects from the email.
// clientID and clientSecret are optional — if empty, the script uses stored credentials.
// onOutput, if non-nil, receives each progress line the script writes to stderr
// (including the authorization URL) as it happens.
// The subprocess is killed after 5 minutes to prevent indefinite hangs.
func RunOAuth2Flow(email, provider, clientID, clientSecret string, onOutput func(string)) error {
	script, err := OAuthScriptPath()
	if err != nil {
		return err
	}

	args := []string{script, "auth", email}
	if provider != "" {
		args = append(args, "--provider", provider)
	}
	if clientID != "" && clientSecret != "" {
		args = append(args, "--client-id", clientID, "--client-secret", clientSecret)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	cmd, err := OAuthCommand(ctx, args...)
	if err != nil {
		return err
	}
	cmd.Stdout = io.Discard

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("oauth2 flow failed: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("oauth2 flow failed: %w", err)
	}

	var stderrBuf bytes.Buffer
	scanner := bufio.NewScanner(stderr)
	for scanner.Scan() {
		line := scanner.Text()
		stderrBuf.WriteString(line)
		stderrBuf.WriteString("\n")
		if onOutput != nil {
			onOutput(line)
		}
	}
	if scanner.Err() != nil {
		// Drain the rest so the script never blocks on a full stderr pipe.
		_, _ = io.Copy(&stderrBuf, stderr)
	}
	if err := cmd.Wait(); err != nil {
		if stderrBuf.Len() > 0 {
			return fmt.Errorf("oauth2 flow failed: %w: %s", err, strings.TrimSpace(stderrBuf.String()))
		}
		return fmt.Errorf("oauth2 flow failed: %w", err)
	}
	return nil
}

// OAuthCommand selects an interpreter before passing any account arguments.
// A failed OAuth operation must never be replayed with another interpreter.
func OAuthCommand(ctx context.Context, args ...string) (*exec.Cmd, error) {
	if runtime.GOOS != "windows" {
		return exec.CommandContext(ctx, "python3", args...), nil
	}
	return windowsOAuthCommand(ctx, args, exec.LookPath, probePython)
}

func probePython(ctx context.Context, path string, prefix []string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// LookPath also finds inactive WindowsApps aliases. Check the runtime
	// without importing user startup hooks or running the OAuth helper.
	args := append(prefix, "-I", "-S", "-c", "import sys; print(sys.version_info.major)")
	out, err := exec.CommandContext(ctx, path, args...).Output()
	return err == nil && strings.TrimSpace(string(out)) == "3"
}

func windowsOAuthCommand(ctx context.Context, args []string, lookup func(string) (string, error), probe func(context.Context, string, []string) bool) (*exec.Cmd, error) {
	for _, candidate := range [][]string{{"python"}, {"py", "-3"}, {"python3"}} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		path, err := lookup(candidate[0])
		if err != nil || !probe(ctx, path, candidate[1:]) {
			continue
		}
		return exec.CommandContext(ctx, path, append(candidate[1:], args...)...), nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("OAuth requires Python 3 on Windows: install Python 3 and check python, py -3 or python3 in your terminal")
}
