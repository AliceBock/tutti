package agentcontext

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
	cliservice "github.com/tutti-os/tutti/services/tuttid/service/cli"
)

type handoffFixture struct {
	state    handoffsharing.Materials
	conflict bool
	writes   int
}

func (s *handoffFixture) GetHandoffMaterials(_ context.Context, workspace, session string) (handoffsharing.Materials, error) {
	if workspace != "ws" || (session != "author" && session != "peer") {
		return handoffsharing.Materials{}, handoffsharing.ErrGroupNotFound
	}
	snapshot := s.state
	snapshot.Items = slices.Clone(snapshot.Items)
	return snapshot, nil
}

func (s *handoffFixture) GetHandoffMaterialIndex(ctx context.Context, workspace, session string) (handoffsharing.MaterialIndex, error) {
	state, err := s.GetHandoffMaterials(ctx, workspace, session)
	return handoffsharing.MaterialIndex{Materials: state}, err
}

func (s *handoffFixture) AppendAgentMaterial(_ context.Context, workspace, session, group string, expected int, item handoffsharing.Material) (handoffsharing.Materials, error) {
	s.writes++
	if s.conflict || expected != s.state.Revision {
		return handoffsharing.Materials{}, handoffsharing.ErrConflict
	}
	if workspace != "ws" || session != "author" {
		return handoffsharing.Materials{}, handoffsharing.ErrGroupNotFound
	}
	normalized, err := handoffsharing.NormalizeMaterials(append(slices.Clone(s.state.Items), item))
	if err != nil {
		return handoffsharing.Materials{}, err
	}
	s.state.Revision++
	for i := range normalized {
		if normalized[i].ID == "" {
			normalized[i].ID = "created"
			normalized[i].SourceSessionID = session
			normalized[i].Revision = s.state.Revision
		}
	}
	s.state.Items = normalized
	return s.state, nil
}

type standardHandoffCapabilities struct{}

func (standardHandoffCapabilities) ResolveAgentSessionCapabilityProjection(context.Context, string, string) (cliservice.AgentSessionCapabilityProjection, error) {
	return cliservice.AgentSessionCapabilityProjection{}, nil
}

func TestHandoffPublicationAndSelectiveRead(t *testing.T) {
	decision := handoffsharing.Material{ID: "existing", Kind: "decision", Title: "Approved", Text: "private decision body", Revision: 2, SourceSessionID: "peer"}
	store := &handoffFixture{state: handoffsharing.Materials{Revision: 4, Items: []handoffsharing.Material{decision}}}
	registry, err := cliservice.NewRegistryFromProviders(newTestProvider(fakeWorkspaceCatalog{}, nil).WithHandoffMaterials(store))
	if err != nil {
		t.Fatal(err)
	}
	registry.AgentSessionCapabilities = standardHandoffCapabilities{}
	request := cliservice.InvokeRequest{
		CommandID: "agent-context.agent.handoff-publish",
		Context:   cliservice.InvokeContext{WorkspaceID: "ws", AgentSessionID: "author"},
		Input:     map[string]any{"kind": "artifact", "title": "Measurements", "text": "17 mm", "evidence": "Run 3"},
	}
	out, err := registry.Invoke(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if out.Value["id"] != "created" || len(store.state.Items) != 2 || store.state.Items[0] != decision {
		t.Fatalf("append result %#v, stored %#v", out.Value, store.state)
	}
	request.CommandID = "agent-context.agent.handoff-materials"
	request.Context.AgentSessionID = "peer"
	request.Input = nil
	index, err := registry.Invoke(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	items := index.Value["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("index %v", items)
	}
	for _, raw := range items {
		if _, ok := raw.(map[string]any)["text"]; ok {
			t.Fatalf("body leaked in index %v", raw)
		}
	}
	request.Input = map[string]any{"id": out.Value["id"]}
	detail, err := registry.Invoke(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Value["agentAuthored"] != true || detail.Value["sourceSessionId"] != "author" || detail.Value["revision"] != 5 || detail.Value["text"] != "17 mm\n\nEvidence: Run 3" {
		t.Fatalf("detail %v", detail.Value)
	}
	request.Context.AgentSessionID = "other"
	if _, err := registry.Invoke(t.Context(), request); err == nil {
		t.Fatal("out-of-group read succeeded")
	}
}

func TestHandoffPublishRejectsOverridesAndStaleWrites(t *testing.T) {
	store := &handoffFixture{}
	commands := newTestProvider(fakeWorkspaceCatalog{}, nil).WithHandoffMaterials(store).Commands()
	publish := commandByID(t, commands, "agent-context.agent.handoff-publish")
	for _, key := range []string{"session-id", "workspace-id", "id", "kind", "text", "evidence"} {
		input := map[string]any{"kind": "task", "title": "Review", "text": "Check measurement", "evidence": "Run 3"}
		input[key] = map[string]string{"session-id": "peer", "workspace-id": "other", "id": "existing", "kind": "decision"}[key]
		_, err := publish.Handler(t.Context(), cliservice.InvokeRequest{Context: cliservice.InvokeContext{WorkspaceID: "ws", AgentSessionID: "author"}, Input: input})
		if !errors.Is(err, cliservice.ErrInvalidInput) || store.writes != 0 {
			t.Fatalf("%s: err=%v writes=%d", key, err, store.writes)
		}
	}
	request := cliservice.InvokeRequest{Context: cliservice.InvokeContext{WorkspaceID: "ws"}, Input: map[string]any{"kind": "task", "title": "Review", "text": "Check measurement", "evidence": "Run 3"}}
	if _, err := publish.Handler(t.Context(), request); !errors.Is(err, cliservice.ErrInvalidInput) || store.writes != 0 {
		t.Fatalf("unbound write err=%v writes=%d", err, store.writes)
	}
	store.conflict = true
	request.Context.AgentSessionID = "author"
	if _, err := publish.Handler(t.Context(), request); !errors.Is(err, handoffsharing.ErrConflict) || store.writes != 1 {
		t.Fatalf("stale write err=%v writes=%d", err, store.writes)
	}
}
