package workspace

import (
	"errors"
	"testing"

	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

func TestHandoffMaterialsAreScopedAndInvalidateReplacedContext(t *testing.T) {
	ctx, store := openHandoffSharingFixture(t)
	const ws = "handoff"
	ids := buildHandoffSharingChain(t, ctx, store, ws)
	seedTerminalAnalyticsSession(t, store, ws, "other", "root", "", "")
	other := addHandoffSharingMember(t, ctx, store, ws, "other", "local:codex")

	first, err := store.SaveHandoffMaterials(ctx, ws, ids[0], 0, []handoffsharing.Material{
		{Kind: "artifact", Title: "Measurements", Text: "PRIVATE_AB_17_MM"},
	})
	if err != nil {
		t.Fatal(err)
	}
	shared, err := store.GetHandoffMaterials(ctx, ws, ids[1])
	if err != nil || len(shared.Items) != 1 || shared.Items[0].Text != "PRIVATE_AB_17_MM" {
		t.Fatalf("same group did not receive the material: %+v, %v", shared, err)
	}
	offer, err := store.GetHandoffSharedContext(ctx, ws, ids[0], ids[1])
	if err != nil || offer.Materials == nil || offer.Materials.Revision != first.Revision || offer.Commit != nil {
		t.Fatalf("non-Git handoff must offer the shared material: %+v, %v", offer, err)
	}
	if _, err := store.AppendAgentMaterial(ctx, ws, other, first.GroupID, 0, handoffsharing.Material{Kind: "task", Title: "Wrong group", Text: "private"}); !errors.Is(err, handoffsharing.ErrConflict) {
		t.Fatalf("same revision in a different group accepted: %v", err)
	}
	separate, err := store.GetHandoffMaterials(ctx, ws, other)
	if err != nil || len(separate.Items) != 0 {
		t.Fatalf("other group read private material: %+v, %v", separate, err)
	}
	addition := append(shared.Items, handoffsharing.Material{Kind: "task", Title: "Check", Text: "pending"})
	added, err := store.SaveHandoffMaterials(ctx, ws, ids[1], first.Revision, addition)
	if err != nil || added.Epoch != first.Epoch || added.Items[0].Revision != first.Revision {
		t.Fatalf("append should preserve the old provider context: %+v, %v", added, err)
	}
	stale := handoffsharing.ContextReference{SharedID: first.ID, MaterialsRevision: first.Revision}
	if _, err := store.ResolveHandoffSharedContext(ctx, ws, ids[1], stale); !errors.Is(err, handoffsharing.ErrConflict) {
		t.Fatalf("old queued material must not expand into new text: %v", err)
	}
	if _, err := store.SaveHandoffMaterials(ctx, ws, ids[0], first.Revision, nil); !errors.Is(err, handoffsharing.ErrConflict) {
		t.Fatalf("stale write got %v", err)
	}
	removed, err := store.SaveHandoffMaterials(ctx, ws, ids[0], added.Revision, added.Items[1:])
	if err != nil || removed.Epoch <= first.Epoch || len(removed.Items) != 1 {
		t.Fatalf("revocation must invalidate older Bot context: %+v, %v", removed, err)
	}
}
