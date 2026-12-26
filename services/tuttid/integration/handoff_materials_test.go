package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	if err != nil || detail.Value["text"] != report+"\n\nEvidence: revision 42" || detail.Value["agentAuthored"] != true || detail.Value["sourceSessionId"] != "source" {
		t.Fatalf("wrong evidence or author: %v %v", detail.Value, err)
	}
	t.Logf("preview %d bytes, report %d bytes (UTF-8)", len(block.Text), len(report))
}
