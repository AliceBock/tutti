package tuttimodeexecution

import (
	"context"
	"errors"
	"testing"

	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
)

type loopDecisionStoreStub struct {
	admission executionbiz.LoopDecisionAdmission
	state     executionbiz.LoopState
	found     bool
	result    executionbiz.LoopDecisionResult
	err       error
	calls     int
}

func (stub *loopDecisionStoreStub) AdmitTuttiModeLoopDecision(
	_ context.Context,
	admission executionbiz.LoopDecisionAdmission,
) (executionbiz.LoopDecisionResult, error) {
	stub.calls++
	stub.admission = admission
	return stub.result, stub.err
}

func (stub *loopDecisionStoreStub) GetTuttiModeLoopState(
	context.Context, string, string,
) (executionbiz.LoopState, bool, error) {
	return stub.state, stub.found, stub.err
}

type loopSettingsResolverStub struct {
	settings executionbiz.LoopSettings
	err      error
	calls    int
}

func (stub *loopSettingsResolverStub) ResolveLoopSettings(
	context.Context, string,
) (executionbiz.LoopSettings, error) {
	stub.calls++
	return stub.settings, stub.err
}

func TestDecideLoopRecordsTypedDecision(t *testing.T) {
	store := &loopDecisionStoreStub{result: executionbiz.LoopDecisionResult{
		ExecutionID: "execution-1", Round: 1,
		Decision: executionbiz.LoopDecisionDirectRepair,
	}}
	service := Service{Loops: store}
	result, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: " w ", IssueID: " issue-1 ",
		CheckpointID: " checkpoint-1 ", ExpectedGraphRevision: 3,
		RequestID: " request-1 ", Decision: " direct_repair ",
	})
	if err != nil {
		t.Fatalf("DecideLoop() error = %v", err)
	}
	if result.ExecutionID != "execution-1" || result.Round != 1 ||
		result.Decision != "direct_repair" {
		t.Fatalf("result = %#v", result)
	}
	if store.calls != 1 ||
		store.admission.WorkspaceID != "w" ||
		store.admission.ActorID != "desktop" ||
		store.admission.Decision != executionbiz.LoopDecisionDirectRepair ||
		len(store.admission.InputSHA256) != 64 {
		t.Fatalf("admission = %#v", store.admission)
	}
}

func TestDecideLoopRejectsInvalidDecisionsBeforeStorage(t *testing.T) {
	store := &loopDecisionStoreStub{}
	service := Service{Loops: store}
	if _, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "i", CheckpointID: "c",
		ExpectedGraphRevision: 1, RequestID: "r", Decision: "keep_going",
	}); !errors.Is(err, executionbiz.ErrLoopDecisionRejected) {
		t.Fatalf("DecideLoop() error = %v, want ErrLoopDecisionRejected", err)
	}
	if store.calls != 0 {
		t.Fatalf("invalid decision reached storage %d times", store.calls)
	}
}

func TestDecideLoopPropagatesStoreRejection(t *testing.T) {
	service := Service{Loops: &loopDecisionStoreStub{
		err: executionbiz.ErrLoopDecisionRejected,
	}}
	_, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "i", CheckpointID: "c",
		ExpectedGraphRevision: 1, RequestID: "r", Decision: "stop_for_manual",
	})
	if !errors.Is(err, executionbiz.ErrLoopDecisionRejected) {
		t.Fatalf("DecideLoop() error = %v", err)
	}
}

func TestResolveLoopSettingsUsesResolverAndDefaults(t *testing.T) {
	defaults, err := (Service{}).resolveLoopSettings(context.Background(), "w")
	if err != nil {
		t.Fatalf("resolveLoopSettings() error = %v", err)
	}
	if defaults.MaxRounds != 2 || defaults.GateMode != "confirm_each_transition" {
		t.Fatalf("default settings = %#v", defaults)
	}
	resolver := &loopSettingsResolverStub{settings: executionbiz.LoopSettings{
		MaxRounds: 4, ExecutionMode: "multi_agent",
		GateMode: "auto_until_decision_or_cap", RolesSignature: "reviewer=x",
	}}
	settings, err := (Service{LoopSettings: resolver}).
		resolveLoopSettings(context.Background(), "w")
	if err != nil {
		t.Fatalf("resolveLoopSettings() error = %v", err)
	}
	if settings.MaxRounds != 4 || settings.ExecutionMode != "multi_agent" ||
		settings.RolesSignature != "reviewer=x" {
		t.Fatalf("resolved settings = %#v", settings)
	}
}
