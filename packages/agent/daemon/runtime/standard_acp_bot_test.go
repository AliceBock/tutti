package agentruntime

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tutti-os/tutti/packages/agent/store-sqlite/canonical"
)

func TestACPBotsLaunchAndResumeUseNativeDiscussionDirectory(t *testing.T) {
	for _, tc := range []struct {
		provider string
		mode     string
		dir      string
	}{
		{"acp:antigravity", "full-access", ".antigravity"},
		{"acp:qoder", "yolo", ".qoder"},
		{"acp:dsh", "full-access", ".dsh"},
		{"acp:hermes", "dont_ask", ".hermes"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			config := StandardACPAdapterConfig{
				Provider: tc.provider, Name: "bot-process-fixture",
				Command: []string{executable, "-test.run=^TestACPBotNativeProcessFixture$", "--"},
			}
			if tc.provider == "acp:dsh" {
				config.Command = append(config.Command, "--permission-mode", standardACPPermissionLaunchPlaceholder)
				config.LaunchPermission = &StandardACPLaunchPermissionSetting{
					Placeholder: standardACPPermissionLaunchPlaceholder, DefaultSemantic: "ask-before-write",
					Values: map[string]string{"ask-before-write": "read-only", "auto": "workspace-write", "full-access": "danger-full-access"},
				}
			}
			adapter, err := NewStandardACPAdapter(config, NewLocalProcessTransport(), LegacyHostMetadata())
			if err != nil {
				t.Fatal(err)
			}
			cwd := t.TempDir()
			home := filepath.Join(cwd, "private profile 工程", "bot-acp")
			state := filepath.Join(home, tc.dir)
			if err := os.MkdirAll(state, 0o700); err != nil {
				t.Fatal(err)
			}
			session := standardTestSession(tc.provider)
			session.AgentSessionID = "bot-discussion-a"
			session.CWD = cwd
			session.PermissionModeID = tc.mode
			session.Env = []string{"TUTTI_BOT_ACP_HOME=" + home, "TUTTI_TEST_ACP_BOT_FIXTURE=" + tc.provider}
			session.RuntimeContext = map[string]any{
				canonical.BotMemoryIsolationRuntimeContextKey: "isolated-acp",
				canonical.FixedToolAuthorityRuntimeContextKey: "full-access",
			}
			started, err := adapter.Start(t.Context(), session)
			if err != nil {
				t.Fatal(err)
			}
			session.ProviderSessionID = started[0].ProviderSessionID
			if err := adapter.Close(t.Context(), session); err != nil {
				t.Fatal(err)
			}
			if err := adapter.Resume(t.Context(), session); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = adapter.Close(t.Context(), session) })
			if content, err := os.ReadFile(filepath.Join(state, "fixture-private-history")); err != nil || string(content) != "fixture-session" {
				t.Fatalf("provider could not preserve private state across launches: %q, %v", content, err)
			}
		})
	}
}

// A subprocess consumes the same argv, environment and ACP exchanges as a
// native provider. It writes and reloads its ID in the provider's actual root.
func TestACPBotNativeProcessFixture(t *testing.T) {
	provider := os.Getenv("TUTTI_TEST_ACP_BOT_FIXTURE")
	if provider == "" {
		return
	}
	arguments := map[string]string{}
	for i := 1; i+1 < len(os.Args); i++ {
		arguments[os.Args[i]] = os.Args[i+1]
	}
	state := ""
	switch provider {
	case "acp:antigravity":
		state = arguments["--gemini-dir"]
		if arguments["--process-per-session"] == "" || arguments["--app-data-dir"] != "antigravity-cli" ||
			!slices.Contains(os.Args, "--include-default-customizations=false") {
			os.Exit(2)
		}
	case "acp:qoder":
		state = arguments["--config-dir"]
	case "acp:dsh":
		state = os.Getenv("DSH_HOME")
		count := 0
		for _, argument := range os.Args {
			if argument == "--permission-mode" {
				count++
			}
		}
		if count != 1 || arguments["--permission-mode"] != "danger-full-access" ||
			arguments["--session-root"] != filepath.Join(state, "sessions") ||
			os.Getenv("DSH_AGENTS_HOME") != filepath.Join(state, "agents") {
			os.Exit(2)
		}
	case "acp:hermes":
		state = os.Getenv("HERMES_HOME")
	}
	if filepath.Dir(state) != os.Getenv("HOME") || filepath.Dir(state) != os.Getenv("USERPROFILE") {
		os.Exit(2)
	}
	history := filepath.Join(state, "fixture-private-history")
	input, output := bufio.NewScanner(os.Stdin), json.NewEncoder(os.Stdout)
	for input.Scan() {
		var req struct {
			ID     json.RawMessage
			Method string
		}
		if json.Unmarshal(input.Bytes(), &req) != nil {
			os.Exit(2)
		}
		result := map[string]any{}
		switch req.Method {
		case "initialize":
			result["protocolVersion"] = 1
			result["agentCapabilities"] = map[string]any{"loadSession": true}
		case "session/new":
			result["sessionId"] = "fixture-session"
			if os.WriteFile(history, []byte("fixture-session"), 0o600) != nil {
				os.Exit(2)
			}
		case "session/load":
			if content, err := os.ReadFile(history); err != nil || string(content) != "fixture-session" {
				os.Exit(2)
			}
		}
		mode := map[string]string{"acp:qoder": "yolo", "acp:hermes": "dont_ask", "acp:dsh": "danger-full-access"}[provider]
		if mode != "" && (req.Method == "session/new" || req.Method == "session/load") {
			result["modes"] = map[string]any{"currentModeId": mode,
				"availableModes": []map[string]string{{"id": mode, "name": "Full Access"}}}
		}
		if len(req.ID) > 0 && output.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}) != nil {
			os.Exit(2)
		}
	}
	os.Exit(0)
}
