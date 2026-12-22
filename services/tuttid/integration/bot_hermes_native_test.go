package integration_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	api "github.com/tutti-os/tutti/services/tuttid/api/generated"
)

// This exercises the installed Hermes ACP process. The language-model
// endpoint is local and deterministic so the test sends no data outward.
func TestTuttidNativeHermesACPBotReturnsLoopbackReply(t *testing.T) {
	if os.Getenv("TUTTI_TEST_NATIVE_HERMES_BOT") != "1" {
		t.Skip("set TUTTI_TEST_NATIVE_HERMES_BOT=1 with the real hermes command on PATH")
	}
	_ = mustBuildDaemonBinary(t)
	launcher, err := exec.LookPath("hermes")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(launcher)+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TUTTI_AGENT_RUNTIME_DIR", filepath.Join(home, "agent-runtimes"))
	hermesHome := filepath.Join(home, ".hermes")
	t.Setenv("HERMES_HOME", hermesHome)
	t.Setenv("HERMES_PROFILE", "")
	if err := os.Mkdir(hermesHome, 0o700); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = io.WriteString(w, `{"data":[{"id":"fixture-model","object":"model"}],"object":"list"}`)
			return
		}
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil || !strings.Contains(string(body), "Hermes native synthetic request") {
			http.Error(w, "model fixture did not receive the Bot request", http.StatusBadRequest)
			return
		}
		requests.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"id\":\"fixture\",\"object\":\"chat.completion.chunk\",\"model\":\"fixture-model\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"HERMES_ACP_LOOPBACK_OK\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(fixture.Close)
	model := fmt.Sprintf("model:\n  default: fixture-model\n  provider: custom\n  base_url: %s/v1\n", fixture.URL)
	if err := os.WriteFile(filepath.Join(hermesHome, "config.yaml"), []byte(model), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "synthetic-fixture-key")
	t.Setenv("OPENAI_BASE_URL", fixture.URL+"/v1")

	state := t.TempDir()
	t.Setenv("TUTTID_LISTENER_INFO_PATH", filepath.Join(state, "run", "tuttid.listener.json"))
	t.Setenv("TUTTID_DB_PATH", filepath.Join(state, "tuttid.db"))
	t.Setenv("TUTTID_LOG_PATH", filepath.Join(state, "logs", "tuttid.log"))
	extension := writeACPBotTestPackage(t, "hermes", "hermes", "dont_ask", []string{"acp"}, []string{"--version"})
	daemon := startTestDaemonInStateDir(t, state, "TUTTI_AGENT_EXTENSION_HERMES_PACKAGE_DIR="+extension)
	daemon.requestWait = 75 * time.Second
	ws := mustRequestJSON[api.StartupWorkspaceResponse](t, daemon, http.MethodGet, "/v1/workspaces/startup", nil, http.StatusOK).Workspace.Id
	bot := mustRequestJSON[api.BotDefinition](t, daemon, http.MethodPost, "/v1/bots", map[string]any{
		"workspaceId": ws, "name": "Native Hermes model fixture", "agentTargetId": "extension:hermes",
		"permission": "full-access", "confirmFullAccess": true,
	}, http.StatusOK)
	path := "/v1/workspaces/" + ws + "/bots/" + bot.Id + "/calls"
	expectACPBotCall(t, daemon, path, "Hermes native synthetic request. Answer the fixture request in one sentence.", "HERMES_ACP_LOOPBACK_OK")
	if requests.Load() == 0 {
		t.Fatal("the native Hermes process never called the configured loopback model")
	}
}
