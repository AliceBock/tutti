package agentextension

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/mod/semver"

	agentruntime "github.com/tutti-os/tutti/packages/agent/daemon/runtime"
	"github.com/tutti-os/tutti/packages/agent/daemon/runtimecmd"
	workspaceservice "github.com/tutti-os/tutti/services/tuttid/service/workspace"
)

// Limit terminal control to the known native CLIs and their tested picker
// versions. A managed binary with a pinned executable identity must continue
// to use the verified ACP launch path until the PTY can enforce that identity.
func nativeBranchRewind(binding RuntimeBinding) agentruntime.ACPBranchRewind {
	if len(binding.Command) == 0 || binding.ExecutableIdentity != nil || !filepath.IsAbs(binding.Command[0]) ||
		(runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(binding.Command[0]), ".exe")) {
		return nil
	}
	version := "v" + binding.Version
	switch binding.Installation.AgentKey {
	case "qoder":
		if semver.Compare(version, "v1.1.100") < 0 || semver.Compare(version, "v1.2.0") >= 0 {
			return nil
		}
	case "antigravity":
		if semver.Compare(version, "v1.5.26") < 0 || semver.Compare(version, "v1.6.0") >= 0 {
			return nil
		}
	default:
		return nil
	}
	return runNativeBranchRewind
}

var rewindTerminalEscape = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)

func runNativeBranchRewind(ctx context.Context, input agentruntime.ACPBranchRewindInput) (string, error) {
	child := input.ChildSessionID
	ready := "Type your message"
	args := []string{"--conversation", child}
	switch input.Process.Provider {
	case "acp:qoder":
		if !canonicalRewindUUID(input.SourceSessionID) || !canonicalRewindUUID(input.ThroughMessageID) {
			return "", errors.New("unsupported Qoder rewind target")
		}
		child = uuid.NewString()
		settings, _ := json.Marshal(map[string]any{"permissions": map[string]any{"trustDirectories": []string{input.Process.CWD}}})
		args = []string{"--resume", input.SourceSessionID, "--resume-session-at", input.ThroughMessageID,
			"--fork-session", "--session-id", child, "--settings", string(settings)}
	case "acp:antigravity":
		if !canonicalRewindUUID(child) || child == input.SourceSessionID || input.Distance < 1 || input.Distance > 128 {
			return "", errors.New("unsupported Antigravity rewind target")
		}
		ready = "? for shortcuts"
		settings, _ := json.Marshal(map[string]any{
			"altScreenMode": "never", "trustedWorkspaces": []string{input.Process.CWD},
		})
		args = append(args, "--settings", string(settings))
	default:
		return "", agentruntime.ErrSessionForkUnsupported
	}
	return child, runRewindConsole(ctx, input.Process, args, ready, input.Distance)
}

func canonicalRewindUUID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id.String() == value
}

func runRewindConsole(ctx context.Context, spec agentruntime.ProcessSpec, args []string, ready string, distance int) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resolver := runtimecmd.Resolver{}
	env := resolver.Env(append(spec.Env, "TERM=xterm-256color"))
	process, err := workspaceservice.NewPlatformTerminalProcessFactory().Start(
		spec.Command[0], args, spec.CWD, env, 132, 38,
	)
	if err != nil {
		return err
	}
	done := make(chan struct{})
	defer func() {
		close(done)
		_ = process.Kill()
		_ = process.Close()
	}()
	go func() { _ = process.Wait() }()
	output := make(chan string, 8)
	go streamRewindOutput(process, output, done)
	wait := func(ctx context.Context, markers ...string) error {
		var raw string
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case next, ok := <-output:
				if !ok {
					return errors.New("native rewind console exited")
				}
				raw += next
				if len(raw) > 128*1024 {
					raw = raw[len(raw)-128*1024:]
				}
				screen := rewindTerminalEscape.ReplaceAllString(raw, "")
				matched := true
				for _, marker := range markers {
					if !strings.Contains(screen, marker) {
						matched = false
					}
				}
				if matched {
					return nil
				}
			}
		}
	}
	send := func(input string) error {
		if _, err := io.WriteString(process, input); err != nil {
			return err
		}
		timer := time.NewTimer(100 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := wait(ctx, ready); err != nil {
		return errors.Join(errors.New("native rewind could not open the conversation"), err)
	}
	if spec.Provider == "acp:antigravity" {
		if err := openAntigravityRewindPicker(ctx, send, wait); err != nil {
			return errors.Join(errors.New("native rewind could not open the chat-only picker"), err)
		}
		for range distance {
			if err := send("\x1b[A"); err != nil {
				return err
			}
		}
		if err := send("\r"); err != nil {
			return err
		}
	}
	// The selected prompt returns to the composer. Exit without sending it.
	// ACP reload, after this process closes, verifies the persisted result.
	if err := send("\x03"); err != nil {
		return err
	}
	return send("\x03")
}

func streamRewindOutput(process io.Reader, output chan<- string, done <-chan struct{}) {
	defer close(output)
	buf := make([]byte, 4096)
	for {
		n, err := process.Read(buf)
		if n != 0 {
			select {
			case output <- string(buf[:n]):
			case <-done:
				// ConPTY can block closing the process while its output is unread.
			}
		}
		if err != nil {
			return
		}
	}
}

func openAntigravityRewindPicker(ctx context.Context, send func(string) error, wait func(context.Context, ...string) error) error {
	// Startup notices can consume Escape. Wait for the prompt's first-Escape
	// hint before sending the second, which opens the conversation-only picker.
	for {
		if err := send("\x1b"); err != nil {
			return err
		}
		attempt, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		err := wait(attempt, "press esc again to rewind")
		cancel()
		if err == nil {
			break
		}
		if ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
	}
	if err := send("\x1b"); err != nil {
		return err
	}
	return wait(ctx, "Rewind Conversation (chat only)", "Workspace and artifact files are left untouched.", "(current)")
}
