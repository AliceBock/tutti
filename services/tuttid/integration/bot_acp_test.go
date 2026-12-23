package integration_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	api "github.com/tutti-os/tutti/services/tuttid/api/generated"
)

var acpBotFixtureModes = map[string]string{
	"antigravity": "full-access",
	"qoder":       "yolo",
	"dsh":         "full-access",
	"hermes":      "dont_ask",
}

func TestTuttidACPBotCatalogSavesAndRunsSelectedExtension(t *testing.T) {
	_ = mustBuildDaemonBinary(t)
	bin := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	const binaryName = "tutti-bot-acp-fixture"
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, binaryName+extension), fixture, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("HERMES_HOME", filepath.Join(os.Getenv("HOME"), ".hermes"))
	t.Setenv("DSH_HOME", filepath.Join(os.Getenv("HOME"), ".dsh"))
	t.Setenv("TUTTI_AGENT_RUNTIME_DIR", filepath.Join(os.Getenv("HOME"), "agent-runtimes"))
	t.Setenv("TUTTI_TEST_ACP_BOT_PROVIDER_FIXTURE", "1")
	version, err := exec.Command(filepath.Join(bin, binaryName+extension),
		"-test.run=^TestTuttidACPBotProviderFixture", "--", "hermes", "--version").CombinedOutput()
	if err != nil || strings.TrimSpace(string(version)) != "1.0.0" {
		t.Fatalf("the test ACP executable could not report its version: %v, %s", err, version)
	}

	var overrides []string
	for key, mode := range acpBotFixtureModes {
		args := []string{"-test.run=^TestTuttidACPBotProviderFixture", "--", key}
		path := writeACPBotTestPackage(t, binaryName, key, mode, args, append(slices.Clone(args), "--version"))
		prefix := "TUTTI_AGENT_EXTENSION_" + strings.ToUpper(key)
		overrides = append(overrides, prefix+"_PACKAGE_DIR="+path, prefix+"_ENABLED=true")
	}
	state := t.TempDir()
	listener := filepath.Join(state, "run", "tuttid.listener.json")
	t.Setenv("TUTTID_LISTENER_INFO_PATH", listener)
	t.Setenv("TUTTID_DB_PATH", filepath.Join(state, "tuttid.db"))
	t.Setenv("TUTTID_LOG_PATH", filepath.Join(state, "logs", "tuttid.log"))
	daemon := startTestDaemonInStateDir(t, state, overrides...)
	daemon.requestWait = 75 * time.Second
	t.Cleanup(func() {
		if t.Failed() {
			data, _ := os.ReadFile(filepath.Join(state, "logs", "tuttid.log"))
			for _, line := range strings.Split(string(data)+"\n"+daemon.stdout.String()+"\n"+daemon.stderr.String(), "\n") {
				if strings.Contains(line, "config_options") || strings.Contains(line, "failed") || strings.Contains(line, "error") {
					t.Log(line)
				}
			}
		}
	})
	ws := mustRequestJSON[api.StartupWorkspaceResponse](t, daemon, http.MethodGet, "/v1/workspaces/startup", nil, http.StatusOK).Workspace.Id
	workspace := "/v1/workspaces/" + ws
	var targets struct{ Items []api.BotTarget }
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
		targets = mustRequestJSON[struct{ Items []api.BotTarget }](t, daemon, http.MethodGet, workspace+"/bot-targets", nil, http.StatusOK)
		extensions := 0
		for _, item := range targets.Items {
			if _, found := acpBotFixtureModes[strings.TrimPrefix(item.Id, "extension:")]; found {
				extensions++
			}
		}
		if extensions == len(acpBotFixtureModes) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	calls := map[string]string{}
	var qoderDefinition api.BotDefinition
	for _, key := range []string{"antigravity", "qoder", "dsh", "hermes"} {
		t.Run(key, func(t *testing.T) {
			targetID := "extension:" + key
			if !slices.ContainsFunc(targets.Items, func(target api.BotTarget) bool {
				return target.Id == targetID && target.Provider == "acp:"+key && target.UnavailableReason == nil &&
					slices.Equal(target.Permissions, []api.BotPermission{api.BotPermissionFullAccess})
			}) {
				t.Fatalf("the installed extension was not offered with Full Access: %+v", targets.Items)
			}
			request := map[string]any{"workspaceId": ws, "name": "Fixture " + key,
				"agentTargetId": targetID, "permission": "full-access"}
			if _, status, _ := requestJSONWithStatus[api.ApiErrorResponse](daemon, http.MethodPost, "/v1/bots", request); status != http.StatusBadRequest {
				t.Fatalf("unconfirmed definition returned HTTP %d", status)
			}
			request["confirmFullAccess"] = true
			if key == "qoder" {
				catalog := mustRequestJSON[api.AgentProviderComposerOptionsResponse](t, daemon, http.MethodPost,
					"/v1/agent-providers/acp:qoder/composer-options", map[string]any{
						"workspaceId": ws, "agentTargetId": targetID, "section": "core",
						"waitForFreshModelCatalog": true, "settings": map[string]any{"model": "fixture-selected"},
					}, http.StatusOK)
				if !slices.ContainsFunc(catalog.ModelConfig.Options, func(option api.AgentProviderComposerConfigOptionValue) bool {
					return option.Value == "fixture-selected"
				}) || !slices.ContainsFunc(catalog.ReasoningConfig.Options, func(option api.AgentProviderComposerConfigOptionValue) bool {
					return option.Value == "high"
				}) {
					t.Fatalf("the same composer catalog used by Bot settings must expose the selected model and effort: %+v", catalog)
				}
				request["model"] = "fixture-selected"
				request["reasoningEffort"] = "high"
				request["skillFiles"] = map[string]string{"local-skills/review.md": "BOT_SKILL_MARKER"}
				request["approvedSkills"] = []string{"local-skills/review.md"}
			}
			bot := mustRequestJSON[api.BotDefinition](t, daemon, http.MethodPost, "/v1/bots", request, http.StatusOK)
			if bot.AgentTargetId != targetID {
				t.Fatalf("stored target = %q", bot.AgentTargetId)
			}
			path := workspace + "/bots/" + bot.Id + "/calls"
			calls[key] = path
			legacy := map[string]any{"id": uuid.NewString(), "prompt": "Do not dispatch without authorization"}
			if _, status, _ := requestJSONWithStatus[api.ApiErrorResponse](daemon, http.MethodPost, path, legacy); status != http.StatusBadRequest {
				t.Fatalf("implicit Full Access call returned HTTP %d", status)
			}
			want := key + " initial"
			if key == "qoder" {
				qoderDefinition = bot
				want += " fixture-selected/high with Skill"
			}
			expectACPBotCall(t, daemon, path, "Remember this synthetic discussion marker", want)
			if key == "qoder" {
				expectACPBotCall(t, daemon, path, "Use the same configured session", want)
			}
		})
	}
	if t.Failed() {
		return
	}
	stopTestDaemon(t, daemon)
	if err := os.Remove(listener); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	daemon = startTestDaemonInStateDir(t, state, overrides...)
	daemon.requestWait = 75 * time.Second
	for _, key := range []string{"antigravity", "qoder", "dsh", "hermes"} {
		t.Run(key+"-restart", func(t *testing.T) {
			want := key + " resumed"
			if key == "qoder" {
				want += " fixture-selected/high with Skill"
			}
			expectACPBotCall(t, daemon, calls[key], "Recall the synthetic discussion marker", want)
			if key == "qoder" {
				saved := mustRequestJSON[api.BotDefinition](t, daemon, http.MethodPost, "/v1/bots", map[string]any{
					"id": qoderDefinition.Id, "workspaceId": ws, "name": qoderDefinition.Name,
					"expectedRevision": qoderDefinition.Revision, "agentTargetId": qoderDefinition.AgentTargetId,
					"permission": "full-access", "confirmFullAccess": true,
					"model": "fixture-selected", "reasoningEffort": "high", "approvedSkills": []string{},
				}, http.StatusOK)
				if saved.Revision != qoderDefinition.Revision+1 || saved.ImportedSkills == nil || len(*saved.ImportedSkills) != 1 {
					t.Fatalf("revocation must preserve the attached Skill for review: %+v", saved)
				}
				expectACPBotCall(t, daemon, calls[key], "Review without the revoked Skill", "qoder initial fixture-selected/high")
			}

		})
	}
}

func expectACPBotCall(t *testing.T, daemon *testDaemon, path, prompt, want string) {
	t.Helper()
	id := uuid.NewString()
	mustRequestJSON[api.BotCall](t, daemon, http.MethodPost, path, map[string]any{
		"id": id, "prompt": prompt, "permission": "full-access",
	}, http.StatusOK)
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		calls := mustRequestJSON[api.BotCallList](t, daemon, http.MethodGet, path, nil, http.StatusOK)
		for _, call := range calls.Items {
			if call.Id != id || call.Status == "running" {
				continue
			}
			if call.Status != "completed" || call.Result == nil || *call.Result != want {
				encoded, _ := json.Marshal(call)
				t.Fatalf("ACP Bot call did not persist the expected reply %q: %s", want, encoded)
			}
			return
		}
		time.Sleep(75 * time.Millisecond)
	}
	t.Fatalf("ACP Bot call did not settle")
}

func writeACPBotTestPackage(t *testing.T, binary, key, mode string, launchArgs, versionArgs []string) string {
	t.Helper()
	path := t.TempDir()
	manifest := map[string]any{
		"schemaVersion": "tutti.agent.manifest.v2", "agentKey": key, "version": "1.0.0",
		"name": "Synthetic " + key, "description": "Synthetic ACP Bot test fixture",
		"localizationInfo": map[string]string{"defaultLocale": "en", "defaultFile": "locales/en.json"},
		"icon":             map[string]string{"type": "asset", "src": "assets/icon.svg"},
		"runtime": map[string]any{
			"kind":    "standard-acp",
			"install": map[string]any{"runner": "npm", "args": []string{"install", "--prefix", "${installRoot}", "@tutti-os/acp-bot-test-fixture@1.0.0"}},
			"launch":  map[string]any{"executable": "${installRoot}/node_modules/.bin/" + binary, "args": launchArgs},
		},
		"profiles": map[string]string{"discovery": "profiles/discovery.json", "composer": "profiles/composer.json"},
	}
	discovery := map[string]any{"schemaVersion": "tutti.agent.discovery.v1", "candidates": []map[string]any{{
		"binaryNames": []string{binary}, "launchArgs": launchArgs,
		"version": map[string]any{"args": versionArgs, "constraint": ">=0.19.0 <2.0.0"},
		"probe":   map[string]any{"kind": "acp-initialize", "timeoutMs": 5000},
	}}}
	composer := map[string]any{
		"schemaVersion": "tutti.agent.composer.v1", "defaultPermissionModeId": mode,
		"permissionModes": []map[string]string{
			{"runtimeId": mode, "semantic": "full-access", "automaticDecision": "approved"},
		},
	}
	switch key {
	case "antigravity", "qoder":
		config := map[string]any{"permission": map[string]string{"acpOptionId": "mode"}}
		if key == "qoder" {
			config["model"] = map[string]string{"acpOptionId": "model"}
			config["reasoning"] = map[string]string{"acpOptionId": "reasoning_effort"}
		}
		composer["configOptions"] = config
	case "hermes":
		composer["permission"] = map[string]string{"source": "acp-session-modes"}
	}
	for name, data := range map[string]any{
		"tutti.agent.json": manifest, "profiles/discovery.json": discovery, "profiles/composer.json": composer,
		"locales/en.json": map[string]any{},
	} {
		filename := filepath.Join(path, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
			t.Fatal(err)
		}
		content, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	assets := filepath.Join(path, "assets")
	if err := os.Mkdir(assets, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "icon.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTuttidACPBotProviderFixture(t *testing.T) {
	if os.Getenv("TUTTI_TEST_ACP_BOT_PROVIDER_FIXTURE") != "1" {
		return
	}
	after := slices.Index(os.Args, "--") + 1
	if after == 0 || after >= len(os.Args) {
		os.Exit(2)
	}
	key := os.Args[after]
	mode := acpBotFixtureModes[key]
	switch key {
	case "antigravity":
		mode = "default"
	case "dsh":
		mode = "danger-full-access"
	}
	if slices.Contains(os.Args, "--version") {
		fmt.Println("1.0.0")
		os.Exit(0)
	}
	home := os.Getenv("HOME")
	history := filepath.Join(home, "fixture-discussion")
	input, output := bufio.NewScanner(os.Stdin), json.NewEncoder(os.Stdout)
	sessionID := uuid.NewString()
	reply := key + " initial"
	model, effort := "fixture-default", "low"
	configOptions := func() []map[string]any {
		return []map[string]any{
			{"id": "mode", "category": "mode", "type": "select", "name": "Mode",
				"currentValue": mode, "options": []map[string]string{{"value": mode, "name": "Full Access"}}},
			{"id": "model", "category": "model", "type": "select", "name": "Model",
				"currentValue": model, "options": []map[string]string{
					{"value": "fixture-default", "name": "Default"}, {"value": "fixture-selected", "name": "Selected"},
				}},
			{"id": "reasoning_effort", "category": "thought_level", "type": "select", "name": "Reasoning",
				"currentValue": effort, "options": []map[string]string{
					{"value": "low", "name": "Low"}, {"value": "high", "name": "High"},
				}},
		}
	}
	for input.Scan() {
		var req struct {
			ID     json.RawMessage
			Method string
			Params struct {
				SessionId, ModeId, ConfigId, Value string
				Prompt                             json.RawMessage
			}
		}
		if json.Unmarshal(input.Bytes(), &req) != nil {
			os.Exit(2)
		}
		result := map[string]any{}
		switch req.Method {
		case "initialize":
			result["protocolVersion"] = 1
			result["agentInfo"] = map[string]string{"name": key, "version": "1.0.0"}
			result["agentCapabilities"] = map[string]any{"loadSession": true}
		case "session/new", "session/load":
			if filepath.Base(home) != "bot-acp" {
				// The ordinary picker discovers this test extension's live
				// inventory without sending a prompt or writing Bot history.
				if key != "qoder" || req.Method != "session/new" {
					os.Exit(3)
				}
				result["sessionId"] = sessionID
				result["configOptions"] = configOptions()
				break
			}
			if req.Method == "session/new" {
				result["sessionId"] = sessionID
				if os.WriteFile(history, []byte(sessionID), 0o600) != nil {
					os.Exit(4)
				}
			} else {
				content, err := os.ReadFile(history)
				if err != nil || string(content) != req.Params.SessionId {
					os.Exit(5)
				}
				sessionID, reply = req.Params.SessionId, key+" resumed"
				if key == "qoder" {
					values, err := os.ReadFile(history + "-settings")
					if err != nil || !strings.Contains(string(values), "/") {
						os.Exit(7)
					}
					model, effort, _ = strings.Cut(string(values), "/")
				}
			}
			result["modes"] = map[string]any{"currentModeId": mode,
				"availableModes": []map[string]string{{"id": mode, "name": "Full Access"}}}
			if key == "qoder" {
				result["configOptions"] = configOptions()
			}
		case "session/set_config_option":
			switch req.Params.ConfigId {
			case "model":
				model = req.Params.Value
			case "reasoning_effort":
				effort = req.Params.Value
			}
			if key == "qoder" {
				result["configOptions"] = configOptions()
			}
		case "session/prompt":
			if filepath.Base(home) != "bot-acp" {
				os.Exit(9)
			}
			message := reply
			if key == "qoder" {
				if os.WriteFile(history+"-settings", []byte(model+"/"+effort), 0o600) != nil {
					os.Exit(8)
				}
				message += " " + model + "/" + effort
				if strings.Contains(string(req.Params.Prompt), "BOT_SKILL_MARKER") {
					message += " with Skill"
				}
			}
			_ = output.Encode(map[string]any{"jsonrpc": "2.0", "method": "session/update",
				"params": map[string]any{"sessionId": sessionID, "update": map[string]any{
					"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": message},
				}}})
			result["stopReason"] = "end_turn"
		case "session/set_mode":
			if req.Params.ModeId != mode {
				_ = output.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID,
					"error": map[string]any{"code": -32602, "message": "Mode is not advertised"}})
				continue
			}
		}
		if len(req.ID) > 0 && output.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}) != nil {
			os.Exit(6)
		}
	}
	os.Exit(0)
}
