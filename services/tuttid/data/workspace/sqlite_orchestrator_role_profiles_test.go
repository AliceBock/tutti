package workspace

import (
	"context"
	"path/filepath"
	"testing"

	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
)

func TestSQLiteStoreOrchestratorRoleProfileRoundTrip(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "orchestrator.db")
	store, err := OpenSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	const workspaceID = "ws-orchestrator"
	seedTerminalAnalyticsWorkspace(t, store, workspaceID)

	if _, found, err := store.GetOrchestratorRoleProfile(ctx, workspaceID); err != nil || found {
		t.Fatalf("initial GetOrchestratorRoleProfile() = found %v, err %v", found, err)
	}

	profile, err := orchestratorprofilebiz.Normalize(orchestratorprofilebiz.Profile{
		WorkspaceID:   workspaceID,
		ExecutionMode: orchestratorprofilebiz.ExecutionModeMultiAgent,
		MaxLoopRounds: 3,
		GateMode:      orchestratorprofilebiz.GateModeAutoUntilDecisionOrCap,
		Roles: map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment{
			orchestratorprofilebiz.RoleReviewer: {
				AgentTargetID: "local:codex", Model: "gpt-5.1",
				ReasoningEffort: "high",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutOrchestratorRoleProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}

	loaded, found, err := store.GetOrchestratorRoleProfile(ctx, workspaceID)
	if err != nil || !found {
		t.Fatalf("GetOrchestratorRoleProfile() = found %v, err %v", found, err)
	}
	if loaded.ExecutionMode != profile.ExecutionMode ||
		loaded.MaxLoopRounds != profile.MaxLoopRounds ||
		loaded.GateMode != profile.GateMode {
		t.Fatalf("loaded profile = %#v", loaded)
	}
	reviewer, ok := loaded.ReviewerAssignment()
	if !ok || reviewer.AgentTargetID != "local:codex" ||
		reviewer.Model != "gpt-5.1" || reviewer.ReasoningEffort != "high" {
		t.Fatalf("loaded reviewer = %#v, %v", reviewer, ok)
	}

	profile.MaxLoopRounds = 4
	if _, err := store.PutOrchestratorRoleProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	updated, _, err := store.GetOrchestratorRoleProfile(ctx, workspaceID)
	if err != nil || updated.MaxLoopRounds != 4 {
		t.Fatalf("updated profile = %#v, err %v", updated, err)
	}
}
