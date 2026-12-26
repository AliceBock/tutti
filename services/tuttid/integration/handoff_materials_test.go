package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/api"
	generated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
	workspacebiz "github.com/tutti-os/tutti/services/tuttid/biz/workspace"
	data "github.com/tutti-os/tutti/services/tuttid/data/workspace"
	agentservice "github.com/tutti-os/tutti/services/tuttid/service/agent"
	cli "github.com/tutti-os/tutti/services/tuttid/service/cli"
	"github.com/tutti-os/tutti/services/tuttid/service/cli/providers/agentcontext"
)

type handoffWorkspace struct{ *data.SQLiteStore }

func (handoffWorkspace) Startup(context.Context) (*workspacebiz.Summary, error) { return nil, nil }
func (handoffWorkspace) ResolveAgentSessionCapabilityProjection(context.Context, string, string) (cli.AgentSessionCapabilityProjection, error) {
	return cli.AgentSessionCapabilityProjection{}, nil
}

func TestHandoffPublicationReachesRecipientWithoutCopyingLongReport(t *testing.T) {
	ctx := t.Context()
	const ws = "handoff"
	store := openIntegrationSQLiteStore(t)
	if err := store.Create(ctx, workspacebiz.Summary{ID: ws, Name: "Handoff"}); err != nil {
		t.Fatal(err)
	}
	seed := func(id, target string) {
		t.Helper()
		_, err := store.ReportSessionState(ctx, agentstore.SessionStateReport{WorkspaceID: ws, AgentSessionID: id, AgentTargetID: target, Origin: "runtime", Provider: "codex", Status: "completed", OccurredAtUnixMS: 1})
		if err != nil {
			t.Fatal(err)
		}
	}
	seed("source", "local:codex")
	target, err := store.ReserveAgentSessionHandoff(ctx, ws, "source", "local:claude-code")
	if err != nil {
		t.Fatal(err)
	}
	seed(target, "local:claude-code")
	if _, err := store.SaveHandoffMaterials(ctx, ws, "source", 0, []handoffsharing.Material{{Kind: "decision", Title: "Scope", Text: "Only commit locally"}}); err != nil {
		t.Fatal(err)
	}
	catalog := handoffWorkspace{store}
	registry, err := cli.NewRegistryFromProviders(agentcontext.NewProviderWithLaunchPublisher(catalog, nil, nil).WithHandoffMaterials(store))
	if err != nil {
		t.Fatal(err)
	}
	registry.AgentSessionCapabilities = catalog
	report := strings.Repeat("private report detail.", 100)
	published, err := registry.Invoke(ctx, cli.InvokeRequest{CommandID: "agent-context.agent.handoff-publish", Context: cli.InvokeContext{WorkspaceID: ws, AgentSessionID: "source"}, Input: map[string]any{"kind": "artifact", "title": "Test report", "text": report, "evidence": "revision 42"}})
	if err != nil {
		t.Fatal(err)
	}
	sharing := agentservice.HandoffSharing{Store: store}
	mux := http.NewServeMux()
	api.RegisterRoutes(mux, api.NewRoutes(api.DaemonAPI{AgentHandoffSharing: sharing}))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("GET", "/v1/workspaces/handoff/agent-sessions/source/handoff/shared?targetSessionId="+target, nil))
	var preview generated.HandoffSharedSnapshot
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &preview) != nil || preview.MaterialsRevision == nil || preview.MaterialPreview == nil || preview.SharedId == nil {
		t.Fatalf("missing preview: %s", response.Body)
	}
	block, err := sharing.ResolveContext(ctx, ws, target, handoffsharing.ContextReference{SharedID: *preview.SharedId, MaterialsRevision: *preview.MaterialsRevision})
	if err != nil || block == nil || block.Text != *preview.MaterialPreview || strings.Contains(block.Text, "private report detail") || !strings.Contains(block.Text, "Only commit locally") || !strings.Contains(block.Text, published.Value["id"].(string)) {
		t.Fatalf("resolved block: %+v %v", block, err)
	}
	detail, err := registry.Invoke(ctx, cli.InvokeRequest{CommandID: "agent-context.agent.handoff-materials", Context: cli.InvokeContext{WorkspaceID: ws, AgentSessionID: target}, Input: map[string]any{"id": published.Value["id"]}})
	if err != nil || detail.Value["members"] != nil || detail.Value["currentGit"] != nil || detail.Value["text"] != report+"\n\nEvidence: revision 42" || detail.Value["agentAuthored"] != true || detail.Value["sourceSessionId"] != "source" {
		t.Fatalf("wrong evidence or author: %v %v", detail.Value, err)
	}
	t.Logf("preview %d bytes, report %d bytes (UTF-8)", len(block.Text), len(report))
}

func TestHandoffIndexReflectsLiveGroupAndInvokingCheckout(t *testing.T) {
	ctx := t.Context()
	const ws = "handoff"
	store := openIntegrationSQLiteStore(t)
	if err := store.Create(ctx, workspacebiz.Summary{ID: ws, Name: "Handoff"}); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is required")
	}
	dir := filepath.Join(t.TempDir(), "Session Checkout")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git: %s %v", out, err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git("init", "-q", "-b", "review")
	git("-c", "user.name=Handoff", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "first")
	seed := func(id, target, cwd string) {
		t.Helper()
		_, err := store.ReportSessionState(ctx, agentstore.SessionStateReport{WorkspaceID: ws, AgentSessionID: id, AgentTargetID: target, Cwd: cwd, Origin: "runtime", Provider: "codex", Status: "active", OccurredAtUnixMS: 1})
		if err != nil {
			t.Fatal(err)
		}
	}
	seed("source", "local:codex", t.TempDir())
	seed("unrelated", "local:codex", dir)
	target, err := store.ReserveAgentSessionHandoff(ctx, ws, "source", "local:claude-code")
	if err != nil {
		t.Fatal(err)
	}
	seed(target, "local:claude-code", dir)
	catalog := handoffWorkspace{store}
	registry, err := cli.NewRegistryFromProviders(agentcontext.NewProviderWithLaunchPublisher(catalog, nil, nil).WithHandoffMaterials(store))
	if err != nil {
		t.Fatal(err)
	}
	registry.AgentSessionCapabilities = catalog
	read := func(id string) map[string]any {
		t.Helper()
		result, err := registry.Invoke(ctx, cli.InvokeRequest{CommandID: "agent-context.agent.handoff-materials", Context: cli.InvokeContext{WorkspaceID: ws, AgentSessionID: id}})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(result.Value)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "unrelated") || strings.Contains(string(raw), filepath.ToSlash(dir)) || strings.Contains(string(raw), strings.ReplaceAll(dir, `\`, `\\`)) {
			t.Fatalf("private data in index: %s", raw)
		}
		var index map[string]any
		if err := json.Unmarshal(raw, &index); err != nil {
			t.Fatal(err)
		}
		return index
	}
	empty := read(target)
	if empty["sharedGit"] != nil || empty["members"] == nil || empty["currentGit"] == nil {
		t.Fatalf("automatic facts before publication: %v", empty)
	}
	members := empty["members"].([]any)
	if len(members) != 2 || members[0].(map[string]any)["sessionId"] != target || members[0].(map[string]any)["activeTurnPhase"] != nil {
		t.Fatalf("unexpected membership or activity: %v", members)
	}
	current := empty["currentGit"].(map[string]any)
	if current["available"] != true || current["branch"] != "review" || current["trackedChanges"] != float64(0) || current["sourceSessionId"] != target {
		t.Fatalf("current checkout: %v", current)
	}
	if _, err := store.SaveHandoffSharedCommit(ctx, ws, "source", handoffsharing.CommitRecord{Commit: handoffsharing.Commit{Repository: "shared", Branch: "main", SHA: strings.Repeat("a", 40), FileChanges: "private paths"}, Note: "private note"}, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "private.txt"), []byte("private contents"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "private.txt")
	turn := func(phase, outcome string, ts int64) {
		t.Helper()
		input := agentstore.TurnTransition{WorkspaceID: ws, AgentSessionID: "source", TurnID: "one", Phase: phase, Outcome: outcome, Origin: agentstore.TurnOriginUserPrompt, OccurredAtUnixMS: ts}
		if outcome != "" {
			input.SettledAtUnixMS = ts
		}
		if _, ok, err := store.AgentCanonicalStore().RecordTurnTransition(ctx, input); err != nil || !ok {
			t.Fatalf("transition %s: %v %v", phase, ok, err)
		}
	}
	turn("submitted", "", 10)
	turn("running", "", 11)
	active := read(target)
	if active["revision"] != float64(0) || active["currentGit"].(map[string]any)["trackedChanges"] != float64(1) || active["members"].([]any)[1].(map[string]any)["activeTurnPhase"] != "running" {
		t.Fatalf("running index: %v", active)
	}
	shared := active["sharedGit"].(map[string]any)
	if shared["sourceSessionId"] != "source" || shared["revision"] != float64(1) || shared["branch"] != "main" || shared["sha"] != strings.Repeat("a", 40) {
		t.Fatalf("saved snapshot: %v", shared)
	}
	turn("waiting", "", 12)
	if peer := read(target)["members"].([]any)[1].(map[string]any); peer["activeTurnPhase"] != "waiting" {
		t.Fatalf("waiting: %v", peer)
	}
	turn("settled", "failed", 13)
	if peer := read(target)["members"].([]any)[1].(map[string]any); peer["activeTurnPhase"] != nil || peer["latestTurnPhase"] != "settled" || peer["latestTurnOutcome"] != "failed" {
		t.Fatalf("settled: %v", peer)
	}
	if other := read("source"); other["currentGit"].(map[string]any)["available"] != false || other["sharedGit"] == nil {
		t.Fatalf("non-Git caller: %v", other)
	}
	if deleted, err := store.DeleteSession(ctx, ws, target); err != nil || !deleted {
		t.Fatalf("delete member: %t %v", deleted, err)
	}
	if _, err := registry.Invoke(ctx, cli.InvokeRequest{CommandID: "agent-context.agent.handoff-materials", Context: cli.InvokeContext{WorkspaceID: ws, AgentSessionID: "source"}}); err == nil {
		t.Fatal("dissolved group still accessible")
	}
}
