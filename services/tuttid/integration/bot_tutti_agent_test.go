package integration_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	api "github.com/tutti-os/tutti/services/tuttid/api/generated"
	workspacedata "github.com/tutti-os/tutti/services/tuttid/data/workspace"
)

// Run with TUTTI_TEST_NATIVE_BOT=1 and the real tutti-agent CLI on PATH.
// Only model inference is replaced with a loopback Chat Completions fixture.
func TestTuttidNativeTuttiAgentBotDiscussionIsolation(t *testing.T) {
	if os.Getenv("TUTTI_TEST_NATIVE_BOT") != "1" {
		t.Skip("set TUTTI_TEST_NATIVE_BOT=1 to exercise the installed Tutti Agent runtime")
	}
	testNativeBotDiscussionIsolation(t, "tutti-agent")
}

func TestTuttidNativeCodexBotDiscussionIsolation(t *testing.T) {
	if os.Getenv("TUTTI_TEST_NATIVE_CODEX_BOT") != "1" {
		t.Skip("set TUTTI_TEST_NATIVE_CODEX_BOT=1 to exercise the installed Codex runtime")
	}
	testNativeBotDiscussionIsolation(t, "codex")
}

func testNativeBotDiscussionIsolation(t *testing.T, provider string) {
	t.Helper()
	codexLauncher := ""
	if provider == "codex" {
		codexLauncher = strings.TrimSpace(os.Getenv("TUTTI_TEST_NATIVE_CODEX_LAUNCHER"))
		if codexLauncher != "" {
			if !filepath.IsAbs(codexLauncher) {
				t.Fatal("TUTTI_TEST_NATIVE_CODEX_LAUNCHER must be the absolute installed Codex path")
			}
			t.Setenv("PATH", filepath.Dir(codexLauncher)+string(os.PathListSeparator)+os.Getenv("PATH"))
		}
	}
	if _, err := exec.LookPath(provider); err != nil {
		t.Fatal(err)
	}
	_ = mustBuildDaemonBinary(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TUTTI_AGENT_HOME", filepath.Join(home, "personal-tutti-agent"))
	codexHome := filepath.Join(home, "personal-codex")
	if provider == "codex" {
		if err := os.Mkdir(codexHome, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CODEX_HOME", codexHome)
	if codexLauncher != "" && runtime.GOOS == "windows" {
		isolateNativeCodexWindowsEnvironment(t, home, codexLauncher)
	}
	t.Setenv("TUTTID_LISTENER_INFO_PATH", "")
	t.Setenv("TUTTID_DB_PATH", "")
	t.Setenv("TUTTID_LOG_PATH", "")
	t.Setenv("TUTTI_CLI_COMMAND", "")

	private := "GROUP_A_" + uuid.NewString()
	fileValue := "EXPLICIT_FILE_" + uuid.NewString()
	projectA := filepath.Join(home, "project-a")
	projectB := filepath.Join(home, "project-b")
	for _, project := range []string{projectA, projectB} {
		if err := os.Mkdir(project, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(projectA, "read-me.txt")
	if err := os.WriteFile(file, []byte(fileValue), 0o600); err != nil {
		t.Fatal(err)
	}
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Logf("fixture received %s %s", r.Method, r.URL.Path)
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = io.WriteString(w, `{"data":[{"id":"gpt-5.4","object":"model"}],"object":"list"}`)
			return
		}
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "invalid model fixture request", http.StatusBadRequest)
			return
		}
		var request struct {
			Stream   bool
			Messages []struct {
				Role    string
				Content json.RawMessage
			}
			Tools []struct {
				Function struct{ Name string }
			}
		}
		if err := json.Unmarshal(body, &request); err != nil {
			http.Error(w, "invalid model fixture JSON", http.StatusBadRequest)
			return
		}
		reply := "FIXTURE_OK"
		if strings.Contains(string(body), "BOT_PROBE") {
			reply = "ISOLATED"
			if strings.Contains(string(body), private) {
				reply = "RECALLED " + private
			}
		}
		for i := len(request.Messages) - 1; i >= 0; i-- {
			message := request.Messages[i]
			if message.Role != "user" {
				continue
			}
			if !strings.Contains(string(message.Content), "BOT_READ_FIXTURE") {
				break
			}
			if strings.Contains(string(body), private) {
				http.Error(w, "explicit file request crossed discussion scopes", http.StatusBadRequest)
				return
			}
			if request.Messages[len(request.Messages)-1].Role == "tool" {
				reply = "FILE_READ_FAILED"
				if strings.Contains(string(request.Messages[len(request.Messages)-1].Content), fileValue) {
					reply = fileValue
				}
				break
			}
			writeNativeBotFileToolCall(w, request.Tools, file)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if !request.Stream {
			_, _ = fmt.Fprintf(w, `{"id":"detected","object":"chat.completion","model":"gpt-5.4","choices":[{"index":0,"message":{"role":"assistant","content":%q},"finish_reason":"stop"}]}`, reply)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"id\":\"bot-fixture\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-5.4\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":%q},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", reply)
	}))
	t.Cleanup(fixture.Close)

	stateDir := t.TempDir()
	logPath := filepath.Join(stateDir, "logs", "tuttid.log")
	listenerPath := filepath.Join(stateDir, "run", "tuttid.listener.json")
	t.Setenv("TUTTID_LOG_PATH", logPath)
	t.Setenv("TUTTID_LISTENER_INFO_PATH", listenerPath)
	daemon := startTestDaemonInStateDir(t, stateDir)
	daemon.requestWait = 75 * time.Second
	t.Cleanup(func() {
		if t.Failed() {
			if data, err := os.ReadFile(logPath); err == nil {
				for _, line := range strings.Split(string(data), "\n") {
					if strings.Contains(line, "level=WARN") || strings.Contains(line, "level=ERROR") {
						t.Log(line)
					}
				}
			}
		}
	})
	ws := mustRequestJSON[api.StartupWorkspaceResponse](t, daemon, http.MethodGet, "/v1/workspaces/startup", nil, http.StatusOK).Workspace.Id
	workspace := "/v1/workspaces/" + ws
	target := "local:" + provider
	if codexLauncher != "" {
		selectNativeCodexForBotTest(t, daemon, codexLauncher)
	}
	choices := mustRequestJSON[struct{ Items []api.BotTarget }](t, daemon, http.MethodGet, workspace+"/bot-targets", nil, http.StatusOK)
	fullOffered := false
	for _, choice := range choices.Items {
		if choice.Id == target && choice.UnavailableReason == nil {
			for _, permission := range choice.Permissions {
				fullOffered = fullOffered || permission == api.BotPermissionFullAccess
			}
		}
	}
	if !fullOffered {
		t.Fatalf("native %s was not offered as a Full Access source: %+v", provider, choices.Items)
	}
	plan := mustRequestJSON[api.ModelPlan](t, daemon, http.MethodPost, workspace+"/model-plans", map[string]any{
		"name": "Bot fixture", "protocol": "openai", "baseUrl": fixture.URL + "/v1", "enabled": true,
		"apiKey": "fixture-only", "defaultModel": "gpt-5.4",
		"models": []api.ModelPlanModel{{Id: "gpt-5.4", Name: "Fixture"}},
	}, http.StatusOK)
	mustRequestJSON[api.DetectModelPlanResponse](t, daemon, http.MethodPost, workspace+"/model-plans/detect",
		map[string]any{"planId": plan.Id, "model": "gpt-5.4"}, http.StatusOK)
	plan = mustRequestJSON[api.ModelPlan](t, daemon, http.MethodGet, workspace+"/model-plans/"+plan.Id, nil, http.StatusOK)
	if plan.Status != "ready" {
		t.Fatalf("loopback fixture plan did not pass detection: %+v", plan.Detection)
	}
	mustRequestJSON[api.AgentModelBinding](t, daemon, http.MethodPut, workspace+"/agent-model-bindings/"+target,
		map[string]any{"modelPlanId": plan.Id, "defaultModel": "gpt-5.4"}, http.StatusOK)
	definition := mustRequestJSON[api.BotDefinition](t, daemon, http.MethodPost, "/v1/bots", map[string]any{
		"name": "Runtime Acceptance", "workspaceId": ws, "agentTargetId": target, "permission": "full-access",
		"allowReferences": true, "confirmFullAccess": true, "model": "gpt-5.4",
	}, http.StatusOK)

	startSource := func(id, permission, cwd string, planning bool) string {
		t.Helper()
		response := mustRequestJSON[api.WorkspaceAgentSessionResponse](t, daemon, http.MethodPost, workspace+"/agent-sessions",
			map[string]any{"agentSessionId": id, "agentTargetId": target, "clientSubmitId": uuid.NewString(),
				"cwd": cwd, "permissionModeId": permission, "planMode": planning, "initialContent": []any{}}, http.StatusCreated)
		return response.Session.Id
	}
	reserve := func(source string) string {
		t.Helper()
		result := mustRequestJSON[struct{ AgentSessionId string }](t, daemon, http.MethodPost, workspace+"/agent-sessions/"+source+"/handoff",
			map[string]any{"agentTargetId": target, "createRequestId": uuid.NewString()}, http.StatusOK)
		return result.AgentSessionId
	}
	a := startSource(uuid.NewString(), "full-access", projectA, false)
	a2 := startSource(reserve(a), "full-access", projectA, false)
	b := startSource(uuid.NewString(), "full-access", projectB, false)
	_ = startSource(reserve(b), "full-access", projectB, false)
	planning := startSource(uuid.NewString(), "full-access", projectA, true)
	calls := workspace + "/bots/" + definition.Id + "/calls"
	rejectFullAccess := func(source string) {
		t.Helper()
		_, status, err := requestJSONWithStatus[api.ApiErrorResponse](daemon, http.MethodPost, calls, map[string]any{
			"id": uuid.NewString(), "sourceSessionId": source, "prompt": "Must reject before launch", "permission": "full-access",
		})
		if status != http.StatusBadRequest || err == nil {
			t.Fatalf("restricted source Full Access request = %d, %v", status, err)
		}
	}
	rejectFullAccess(planning)

	call := func(source, permission, prompt, expect string) api.BotCall {
		t.Helper()
		id := uuid.NewString()
		input := map[string]any{"id": id, "prompt": prompt}
		if source != "" {
			input["sourceSessionId"] = source
		}
		if permission != "" {
			input["permission"] = permission
		}
		mustRequestJSON[api.BotCall](t, daemon, http.MethodPost, calls, input, http.StatusOK)
		query := calls
		if source != "" {
			query += "?sourceSessionId=" + source
		}
		deadline := time.Now().Add(55 * time.Second)
		for time.Now().Before(deadline) {
			items := mustRequestJSON[api.BotCallList](t, daemon, http.MethodGet, query, nil, http.StatusOK)
			for _, item := range items.Items {
				if item.Id != id || item.Status == "running" {
					continue
				}
				if item.Status != "completed" || item.Result == nil || *item.Result != expect {
					db, err := workspacedata.OpenSQLiteStore(filepath.Join(stateDir, "tuttid.db"))
					if err == nil {
						state, _ := db.ReadBotState(t.Context(), definition.Id)
						for _, record := range state.Calls {
							if record.ID == id {
								page, _, _ := db.ListSessionMessages(t.Context(), agentstore.ListSessionMessagesInput{
									WorkspaceID: ws, AgentSessionID: record.TargetSessionID, Limit: 20,
								})
								for _, message := range page.Messages {
									t.Logf("native turn %s: %v", message.Kind, message.Payload)
								}
							}
						}
						_ = db.Close()
					}
					encoded, _ := json.Marshal(item)
					t.Fatalf("Bot call %q did not settle with the expected context: %s", prompt, encoded)
				}
				t.Logf("completed %s call through the native runtime", *item.Permission)
				return item
			}
			time.Sleep(80 * time.Millisecond)
		}
		t.Fatalf("Bot call %q did not settle", prompt)
		return api.BotCall{}
	}
	first := call(a, "full-access", "Remember this synthetic discussion marker: "+private, "FIXTURE_OK")
	call(a2, "full-access", "BOT_PROBE same group", "RECALLED "+private)
	call(b, "full-access", "BOT_PROBE other group", "ISOLATED")
	call("", "full-access", "BOT_PROBE independent", "ISOLATED")
	mustRequestJSON[api.WorkspaceAgentSessionResponse](t, daemon, http.MethodPost, workspace+"/agent-sessions/"+a+"/settings",
		map[string]any{"permissionModeId": "read-only"}, http.StatusOK)
	rejectFullAccess(a)
	oldClient := call(a, "", "BOT_PROBE old client", "ISOLATED")
	if oldClient.Permission == nil || *oldClient.Permission != api.BotPermissionReadOnly {
		t.Fatalf("legacy call permission = %v", oldClient.Permission)
	}
	_, status, _ := requestJSONWithStatus[api.ApiErrorResponse](daemon, http.MethodPost, calls, map[string]any{
		"id": uuid.NewString(), "sourceSessionId": b, "permission": "full-access", "prompt": "Cross-group quote",
		"references": []api.BotReference{{SessionId: &a, MessageId: "bot-reply:" + definition.Id + ":" + first.Id}},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("cross-group quote status = %d", status)
	}

	stopTestDaemon(t, daemon)
	if err := os.Remove(listenerPath); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	daemon = startTestDaemonInStateDir(t, stateDir)
	daemon.requestWait = 75 * time.Second
	call(a2, "full-access", "BOT_PROBE same group after restart", "RECALLED "+private)
	call(b, "full-access", "BOT_PROBE other group after restart", "ISOLATED")
	call(b, "full-access", "BOT_READ_FIXTURE Read the contents of this specified project file: "+file, fileValue)
}

func isolateNativeCodexWindowsEnvironment(t *testing.T, home, launcher string) {
	t.Helper()
	for _, name := range []string{"APPDATA", "LOCALAPPDATA", "TEMP"} {
		directory := filepath.Join(home, strings.ToLower(name))
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, directory)
	}
	t.Setenv("TMP", os.Getenv("TEMP"))
	for _, name := range []string{"CODEX_MANAGED_BY_NPM", "CODEX_MANAGED_PACKAGE_ROOT", "TUTTI_AGENT_RUNTIME_DIR", "TUTTI_APP_RUNTIME_CACHE_ROOT"} {
		t.Setenv(name, "")
	}
	paths := []string{filepath.Dir(launcher)}
	if shell := os.Getenv("TUTTI_MANAGED_POSIX_SHELL"); shell != "" {
		paths = append(paths, filepath.Dir(shell))
	}
	if windows := os.Getenv("SystemRoot"); windows != "" {
		paths = append(paths, filepath.Join(windows, "System32"), filepath.Join(windows, "System32", "WindowsPowerShell", "v1.0"), windows)
	}
	t.Setenv("PATH", strings.Join(paths, string(os.PathListSeparator)))
}

func selectNativeCodexForBotTest(t *testing.T, daemon *testDaemon, launcher string) {
	t.Helper()
	requested, err := os.Stat(launcher)
	if err != nil {
		t.Fatal(err)
	}
	catalog := mustRequestJSON[api.AgentProviderRuntimeCatalogResponse](t, daemon, http.MethodGet,
		"/v1/agent-providers/codex/runtime-candidates", nil, http.StatusOK)
	for _, candidate := range catalog.Candidates {
		file, statErr := os.Stat(candidate.LauncherPath)
		if statErr != nil || !os.SameFile(requested, file) {
			continue
		}
		if !candidate.AppServerReady {
			reason := "unknown"
			if candidate.ReasonCode != nil {
				reason = *candidate.ReasonCode
			}
			t.Fatalf("requested Codex candidate is unavailable (%s): %s", reason, candidate.LauncherPath)
		}
		mustRequestJSON[api.AgentProviderRuntimeCatalogResponse](t, daemon, http.MethodPut,
			"/v1/agent-providers/codex/runtime-selection", api.SetAgentProviderRuntimeSelectionRequest{
				CandidateId: candidate.Id, Revision: catalog.Revision,
			}, http.StatusOK)
		return
	}
	t.Fatalf("requested Codex launcher did not appear in the isolated runtime catalog: %+v", catalog.Candidates)
}

func writeNativeBotFileToolCall(w http.ResponseWriter, tools []struct{ Function struct{ Name string } }, file string) {
	command := "cat -- '" + strings.ReplaceAll(file, "'", "'\"'\"'") + "'"
	if runtime.GOOS == "windows" {
		command = "Get-Content -LiteralPath '" + strings.ReplaceAll(file, "'", "''") + "'"
	}
	for _, tool := range tools {
		var args map[string]string
		switch tool.Function.Name {
		case "shell_command":
			args = map[string]string{"command": command}
		case "exec_command":
			args = map[string]string{"cmd": command}
		default:
			continue
		}
		encoded, _ := json.Marshal(args)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"id\":\"file-tool\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-5.4\",\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"read-fixture\",\"type\":\"function\",\"function\":{\"name\":%q,\"arguments\":%q}}]},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n", tool.Function.Name, string(encoded))
		return
	}
	http.Error(w, "Full Access runtime did not advertise a shell tool", http.StatusBadRequest)
}
