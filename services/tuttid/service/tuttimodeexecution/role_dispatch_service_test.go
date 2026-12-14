package tuttimodeexecution

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
)

func strconvItoa(value int) string {
	return fmt.Sprintf("%d", value)
}

type roleDispatchStoreStub struct {
	dispatches map[string]executionbiz.RoleDispatch
	failures   map[string]string
	settled    int
	admitted   int
}

func newRoleDispatchStoreStub() *roleDispatchStoreStub {
	return &roleDispatchStoreStub{
		dispatches: map[string]executionbiz.RoleDispatch{},
		failures:   map[string]string{},
	}
}

func (stub *roleDispatchStoreStub) AdmitTuttiModeRoleDispatch(
	_ context.Context,
	admission executionbiz.RoleDispatchAdmission,
) (executionbiz.RoleDispatch, error) {
	stub.admitted++
	if existing, ok := stub.dispatches[admission.DispatchID]; ok {
		return existing, nil
	}
	dispatch := executionbiz.RoleDispatch{
		ID: admission.DispatchID, WorkspaceID: admission.WorkspaceID,
		ExecutionID: admission.ExecutionID, IssueID: admission.IssueID,
		CheckpointID: admission.CheckpointID, GraphRevision: admission.GraphRevision,
		Round: admission.Round, Role: admission.Role, Decision: admission.Decision,
		ArchitectureSessionID: admission.ArchitectureSessionID,
		AgentTargetID:         admission.AgentTargetID,
		Model:                 admission.Model, ReasoningEffort: admission.ReasoningEffort,
		SessionID:      admission.SessionID,
		ClientSubmitID: admission.ClientSubmitID,
		Status:         executionbiz.RoleDispatchPrepared,
	}
	stub.dispatches[dispatch.ID] = dispatch
	return dispatch, nil
}

func (stub *roleDispatchStoreStub) MarkTuttiModeRoleDispatchDispatched(
	_ context.Context, _ string, dispatchID string, _ string, turnID string, _ time.Time,
) error {
	dispatch, ok := stub.dispatches[dispatchID]
	if !ok {
		return executionbiz.ErrRoleDispatchRejected
	}
	dispatch.Status = executionbiz.RoleDispatchDispatched
	dispatch.TurnID = turnID
	stub.dispatches[dispatchID] = dispatch
	return nil
}

func (stub *roleDispatchStoreStub) MarkTuttiModeRoleDispatchSettled(
	_ context.Context, _ string, sessionID string, turnID string, _ time.Time,
) (executionbiz.RoleDispatch, bool, error) {
	for id, dispatch := range stub.dispatches {
		if dispatch.SessionID != sessionID || dispatch.TurnID != turnID {
			continue
		}
		if dispatch.Status == executionbiz.RoleDispatchSettled {
			return dispatch, false, nil
		}
		dispatch.Status = executionbiz.RoleDispatchSettled
		stub.dispatches[id] = dispatch
		stub.settled++
		return dispatch, true, nil
	}
	return executionbiz.RoleDispatch{}, false, nil
}

func (stub *roleDispatchStoreStub) FailTuttiModeRoleDispatch(
	_ context.Context, _ string, dispatchID string, reason string, _ time.Time,
) error {
	stub.failures[dispatchID] = reason
	return nil
}

func (stub *roleDispatchStoreStub) ListPreparedTuttiModeRoleDispatches(
	_ context.Context,
	workspaceID string,
) ([]executionbiz.RoleDispatch, error) {
	var prepared []executionbiz.RoleDispatch
	for _, dispatch := range stub.dispatches {
		if dispatch.WorkspaceID == workspaceID &&
			dispatch.Status == executionbiz.RoleDispatchPrepared {
			prepared = append(prepared, dispatch)
		}
	}
	return prepared, nil
}

func (stub *roleDispatchStoreStub) GetTuttiModeRoleDispatch(
	_ context.Context, _ string, dispatchID string,
) (executionbiz.RoleDispatch, error) {
	dispatch, ok := stub.dispatches[dispatchID]
	if !ok {
		return executionbiz.RoleDispatch{}, executionbiz.ErrRoleDispatchRejected
	}
	return dispatch, nil
}

type recordingRoleTarget struct {
	launches []executionbiz.RoleLaunch
	err      error
	index    int
	observe  func() (executionbiz.RoleSessionObservation, error)
}

func (target *recordingRoleTarget) ExecuteRole(
	_ context.Context,
	launch executionbiz.RoleLaunch,
) (executionbiz.RoleDelivery, error) {
	target.launches = append(target.launches, launch)
	if target.err != nil {
		return executionbiz.RoleDelivery{}, target.err
	}
	target.index++
	return executionbiz.RoleDelivery{
		CanonicalSessionID: launch.SessionID,
		CanonicalTurnID:    "role-turn-" + strconvItoa(target.index),
	}, nil
}

func (target *recordingRoleTarget) ObserveRoleSession(
	context.Context, string, string,
) (executionbiz.RoleSessionObservation, error) {
	if target.observe != nil {
		return target.observe()
	}
	return executionbiz.RoleSessionObservation{}, nil
}

type roleAssignmentStub struct {
	assignments map[string]orchestratorprofilebiz.Assignment
}

func (stub roleAssignmentStub) ResolveRoleAssignment(
	_ context.Context, _ string, role string,
) (orchestratorprofilebiz.Assignment, bool, error) {
	assignment, ok := stub.assignments[role]
	return assignment, ok, nil
}

type roleWakeStub struct {
	prepared int
	issueID  string
}

func (stub *roleWakeStub) PrepareTuttiModeRoleSettledWake(
	_ context.Context, _ string, issueID string, _ time.Time,
) error {
	stub.prepared++
	stub.issueID = issueID
	return nil
}

func roleTestService(
	loop *loopDecisionStoreStub,
	store *roleDispatchStoreStub,
	target *recordingRoleTarget,
	roles map[string]orchestratorprofilebiz.Assignment,
) Service {
	return Service{
		Loops: loop, RoleDispatches: store, RoleDispatchTargets: target,
		RoleAssignments: roleAssignmentStub{assignments: roles},
		Clock:           func() time.Time { return time.Unix(0, 0).UTC() },
	}
}

func TestDecideLoopDispatchesAssignedRepairRole(t *testing.T) {
	loop := &loopDecisionStoreStub{result: executionbiz.LoopDecisionResult{
		ExecutionID: "execution-1", Round: 1,
		Decision: executionbiz.LoopDecisionDirectRepair,
	}}
	store := newRoleDispatchStoreStub()
	target := &recordingRoleTarget{}
	service := roleTestService(loop, store, target, map[string]orchestratorprofilebiz.Assignment{
		"repair_planner": {
			AgentTargetID: "local:codex", Model: "gpt-5.1",
			ReasoningEffort: "high",
		},
	})
	result, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "issue-1", CheckpointID: "checkpoint-1",
		ExpectedGraphRevision: 2, RequestID: "decision-1", Decision: "direct_repair",
	})
	if err != nil {
		t.Fatalf("DecideLoop() error = %v", err)
	}
	if result.DispatchStatus != "dispatched" || result.DispatchID == "" {
		t.Fatalf("dispatch result = %#v", result)
	}
	if len(target.launches) != 1 {
		t.Fatalf("role launches = %#v", target.launches)
	}
	launch := target.launches[0]
	if launch.Role != "repair_planner" || launch.ReadOnly ||
		launch.AgentTargetID != "local:codex" || launch.Model != "gpt-5.1" ||
		launch.ReasoningEffort != "high" ||
		launch.SessionID == "" || launch.ClientSubmitID == "" {
		t.Fatalf("role launch = %#v", launch)
	}
	if store.dispatches[result.DispatchID].Status != executionbiz.RoleDispatchDispatched {
		t.Fatalf("stored dispatch = %#v", store.dispatches[result.DispatchID])
	}
}

func TestDecideLoopDispatchesReadOnlyArchitectureAdvisor(t *testing.T) {
	loop := &loopDecisionStoreStub{result: executionbiz.LoopDecisionResult{
		ExecutionID: "execution-1", Round: 1,
		Decision: executionbiz.LoopDecisionArchitectureThenRepair,
	}}
	target := &recordingRoleTarget{}
	service := roleTestService(
		loop, newRoleDispatchStoreStub(), target,
		map[string]orchestratorprofilebiz.Assignment{
			"architecture_advisor": {AgentTargetID: "local:claude-code"},
		},
	)
	result, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "issue-1", CheckpointID: "checkpoint-1",
		ExpectedGraphRevision: 2, RequestID: "decision-2",
		Decision: "architecture_then_repair",
	})
	if err != nil || result.DispatchStatus != "dispatched" {
		t.Fatalf("DecideLoop() = %#v, error = %v", result, err)
	}
	if len(target.launches) != 1 || !target.launches[0].ReadOnly ||
		target.launches[0].Role != "architecture_advisor" {
		t.Fatalf("architecture launch = %#v", target.launches)
	}
}

func TestDecideLoopSkipsDispatchWithoutAssignedRole(t *testing.T) {
	loop := &loopDecisionStoreStub{result: executionbiz.LoopDecisionResult{
		ExecutionID: "execution-1", Round: 1,
		Decision: executionbiz.LoopDecisionDirectRepair,
	}}
	target := &recordingRoleTarget{}
	service := roleTestService(loop, newRoleDispatchStoreStub(), target, nil)
	result, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "issue-1", CheckpointID: "checkpoint-1",
		ExpectedGraphRevision: 2, RequestID: "decision-3",
		Decision: "direct_repair",
	})
	if err != nil {
		t.Fatalf("DecideLoop() error = %v", err)
	}
	if result.DispatchStatus != "skipped_no_role" || len(target.launches) != 0 {
		t.Fatalf("result = %#v, launches = %#v", result, target.launches)
	}
}

func TestDecideLoopReportsDispatchFailure(t *testing.T) {
	loop := &loopDecisionStoreStub{result: executionbiz.LoopDecisionResult{
		ExecutionID: "execution-1", Round: 1,
		Decision: executionbiz.LoopDecisionDirectRepair,
	}}
	target := &recordingRoleTarget{err: errors.New("provider offline")}
	service := roleTestService(
		loop, newRoleDispatchStoreStub(), target,
		map[string]orchestratorprofilebiz.Assignment{
			"repair_planner": {AgentTargetID: "local:codex"},
		},
	)
	result, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "issue-1", CheckpointID: "checkpoint-1",
		ExpectedGraphRevision: 2, RequestID: "decision-4",
		Decision: "direct_repair",
	})
	if err != nil {
		t.Fatalf("DecideLoop() error = %v", err)
	}
	if result.DispatchStatus != "failed" || result.DispatchError == "" {
		t.Fatalf("result = %#v", result)
	}
}

func TestSettleArchitectureDispatchChainsRepair(t *testing.T) {
	loop := &loopDecisionStoreStub{result: executionbiz.LoopDecisionResult{
		ExecutionID: "execution-1", Round: 1,
		Decision: executionbiz.LoopDecisionArchitectureThenRepair,
	}}
	store := newRoleDispatchStoreStub()
	target := &recordingRoleTarget{}
	wakes := &roleWakeStub{}
	service := roleTestService(
		loop, store, target,
		map[string]orchestratorprofilebiz.Assignment{
			"architecture_advisor": {AgentTargetID: "local:claude-code"},
			"repair_planner":       {AgentTargetID: "local:codex"},
		},
	)
	service.RoleWakes = wakes
	result, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "issue-1", CheckpointID: "checkpoint-1",
		ExpectedGraphRevision: 2, RequestID: "decision-5",
		Decision: "architecture_then_repair",
	})
	if err != nil || result.DispatchStatus != "dispatched" {
		t.Fatalf("DecideLoop() = %#v, error = %v", result, err)
	}
	architecture := target.launches[0]
	if err := service.SettleRoleDispatch(
		context.Background(), "w", architecture.SessionID, "role-turn-1",
	); err != nil {
		t.Fatalf("SettleRoleDispatch() error = %v", err)
	}
	if len(target.launches) != 2 {
		t.Fatalf("role launches after settle = %#v", target.launches)
	}
	repair := target.launches[1]
	if repair.Role != "repair_planner" ||
		repair.ArchitectureSessionID != architecture.SessionID {
		t.Fatalf("chained repair launch = %#v", repair)
	}
	if wakes.prepared != 0 {
		t.Fatalf("wake was prepared before repair settled: %d", wakes.prepared)
	}
	if err := service.SettleRoleDispatch(
		context.Background(), "w", repair.SessionID, "role-turn-2",
	); err != nil {
		t.Fatalf("SettleRoleDispatch(repair) error = %v", err)
	}
	if wakes.prepared != 1 || wakes.issueID != "issue-1" {
		t.Fatalf("wake after repair settle = %#v", wakes)
	}
}

func TestDecideLoopUsesRoleTargetOverride(t *testing.T) {
	loop := &loopDecisionStoreStub{result: executionbiz.LoopDecisionResult{
		ExecutionID: "execution-1", Round: 1,
		Decision: executionbiz.LoopDecisionDirectRepair,
	}}
	target := &recordingRoleTarget{}
	service := roleTestService(
		loop, newRoleDispatchStoreStub(), target,
		map[string]orchestratorprofilebiz.Assignment{
			"repair_planner": {AgentTargetID: "local:codex"},
		},
	)
	_, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "issue-1", CheckpointID: "checkpoint-1",
		ExpectedGraphRevision: 2, RequestID: "decision-override",
		Decision: "direct_repair",
		RoleTargetOverride: orchestratorprofilebiz.Assignment{
			AgentTargetID: "local:antigravity", Model: "gemini-3",
			ReasoningEffort: "high",
		},
	})
	if err != nil {
		t.Fatalf("DecideLoop() error = %v", err)
	}
	if len(target.launches) != 1 {
		t.Fatalf("launches = %#v", target.launches)
	}
	launch := target.launches[0]
	if launch.AgentTargetID != "local:antigravity" || launch.Model != "gemini-3" ||
		launch.ReasoningEffort != "high" || launch.Role != "repair_planner" {
		t.Fatalf("override launch = %#v", launch)
	}
}

func TestDecideLoopRejectsOverrideWithoutTarget(t *testing.T) {
	service := roleTestService(
		&loopDecisionStoreStub{}, newRoleDispatchStoreStub(),
		&recordingRoleTarget{}, nil,
	)
	_, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "i", CheckpointID: "c",
		ExpectedGraphRevision: 1, RequestID: "r", Decision: "direct_repair",
		RoleTargetOverride: orchestratorprofilebiz.Assignment{Model: "gpt-5"},
	})
	if !errors.Is(err, executionbiz.ErrLoopDecisionRejected) {
		t.Fatalf("DecideLoop() error = %v, want rejection", err)
	}
}

func TestRecoverRoleDispatchesLaunchesPreparedOnce(t *testing.T) {
	store := newRoleDispatchStoreStub()
	store.dispatches["dispatch-prepared"] = executionbiz.RoleDispatch{
		ID: "dispatch-prepared", WorkspaceID: "w", ExecutionID: "execution-1",
		IssueID: "issue-1", CheckpointID: "checkpoint-1", GraphRevision: 2,
		Round: 1, Role: "repair_planner", Decision: executionbiz.LoopDecisionDirectRepair,
		AgentTargetID: "local:codex", SessionID: "role-session-1",
		ClientSubmitID: "tutti-role-dispatch:dispatch-prepared",
		Status:         executionbiz.RoleDispatchPrepared,
	}
	target := &recordingRoleTarget{}
	service := Service{RoleDispatches: store, RoleDispatchTargets: target}
	if err := service.RecoverRoleDispatches(context.Background(), "w"); err != nil {
		t.Fatalf("RecoverRoleDispatches() error = %v", err)
	}
	if len(target.launches) != 1 {
		t.Fatalf("recovered launches = %#v", target.launches)
	}
	if store.dispatches["dispatch-prepared"].Status != executionbiz.RoleDispatchDispatched {
		t.Fatalf("recovered dispatch = %#v", store.dispatches["dispatch-prepared"])
	}
	if err := service.RecoverRoleDispatches(context.Background(), "w"); err != nil {
		t.Fatalf("second RecoverRoleDispatches() error = %v", err)
	}
	if len(target.launches) != 1 {
		t.Fatalf("second recovery duplicated launches = %#v", target.launches)
	}
}

func TestDecideLoopRepairPromptMentionsMultiAgentBridge(t *testing.T) {
	loop := &loopDecisionStoreStub{result: executionbiz.LoopDecisionResult{
		ExecutionID: "execution-1", Round: 1,
		Decision: executionbiz.LoopDecisionDirectRepair,
	}}
	target := &recordingRoleTarget{}
	service := roleTestService(
		loop, newRoleDispatchStoreStub(), target,
		map[string]orchestratorprofilebiz.Assignment{
			"repair_planner": {AgentTargetID: "local:codex"},
		},
	)
	service.LoopSettings = &loopSettingsResolverStub{settings: executionbiz.LoopSettings{
		MaxRounds: 2, ExecutionMode: "multi_agent", GateMode: "confirm_each_transition",
	}}
	_, err := service.DecideLoop(context.Background(), LoopDecisionInput{
		WorkspaceID: "w", IssueID: "issue-1", CheckpointID: "checkpoint-1",
		ExpectedGraphRevision: 2, RequestID: "decision-multi",
		Decision: "direct_repair",
	})
	if err != nil {
		t.Fatalf("DecideLoop() error = %v", err)
	}
	if len(target.launches) != 1 ||
		!strings.Contains(target.launches[0].Prompt, "my-to-tickets") {
		t.Fatalf("multi-agent repair prompt = %#v", target.launches)
	}
}

type roleTargetValidatorFunc func(context.Context, string) error

func (validate roleTargetValidatorFunc) ValidateRoleTarget(ctx context.Context, id string) error {
	return validate(ctx, id)
}

func TestRoleTargetOverrideRejectedBeforeAdmission(t *testing.T) {
	store := &loopDecisionStoreStub{}
	service := Service{Loops: store, RoleTargets: roleTargetValidatorFunc(func(_ context.Context, id string) error {
		if id == "enabled" {
			return nil
		}
		return errors.New("target disabled")
	})}
	input := LoopDecisionInput{
		WorkspaceID: "w", IssueID: "i", CheckpointID: "c", ExpectedGraphRevision: 1,
		RequestID: "r", Decision: "direct_repair",
		RoleTargetOverride: orchestratorprofilebiz.Assignment{AgentTargetID: " disabled "},
	}
	if _, err := service.DecideLoop(context.Background(), input); !errors.Is(err, executionbiz.ErrLoopDecisionRejected) || store.calls != 0 {
		t.Fatalf("disabled override: err=%v admission calls=%d", err, store.calls)
	}
	input.RoleTargetOverride.AgentTargetID = " enabled "
	if _, err := service.DecideLoop(context.Background(), input); err != nil || store.calls != 1 {
		t.Fatalf("enabled override: err=%v admission calls=%d", err, store.calls)
	}
}

func TestRecoverRoleDispatchReconcilesExistingTurn(t *testing.T) {
	for _, test := range []struct {
		name                      string
		afterLaunchError, settled bool
	}{
		{name: "running"},
		{name: "settled", settled: true},
		{name: "found after ambiguous launch error", afterLaunchError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newRoleDispatchStoreStub()
			store.dispatches["dispatch"] = executionbiz.RoleDispatch{
				ID: "dispatch", SessionID: "session", WorkspaceID: "workspace",
				IssueID: "issue", Status: executionbiz.RoleDispatchPrepared,
			}
			target := &recordingRoleTarget{err: errors.New("launch response lost")}
			target.observe = func() (executionbiz.RoleSessionObservation, error) {
				if test.afterLaunchError && len(target.launches) == 0 {
					return executionbiz.RoleSessionObservation{}, nil
				}
				return executionbiz.RoleSessionObservation{Found: true, TurnID: "observed-turn", Settled: test.settled}, nil
			}
			wakes := &roleWakeStub{}
			service := Service{RoleDispatches: store, RoleDispatchTargets: target, RoleWakes: wakes}
			if err := service.RecoverRoleDispatches(context.Background(), "workspace"); err != nil {
				t.Fatal(err)
			}
			wantStatus, wantLaunches, wantWakes := executionbiz.RoleDispatchDispatched, 0, 0
			if test.afterLaunchError {
				wantLaunches = 1
			}
			if test.settled {
				wantStatus, wantWakes = executionbiz.RoleDispatchSettled, 1
			}
			got := store.dispatches["dispatch"]
			if got.Status != wantStatus || got.TurnID != "observed-turn" || len(target.launches) != wantLaunches ||
				wakes.prepared != wantWakes || len(store.failures) != 0 {
				t.Fatalf("dispatch=%#v launches=%d wakes=%d failures=%v", got, len(target.launches), wakes.prepared, store.failures)
			}
		})
	}
}

func TestPreparedRoleCannotSwitchModelsOnRetry(t *testing.T) {
	target := &recordingRoleTarget{}
	store := newRoleDispatchStoreStub()
	service := roleTestService(&loopDecisionStoreStub{}, store, target, nil)
	decision := executionbiz.LoopDecisionDirectRepair
	role := orchestratorprofilebiz.RoleRepairPlanner
	fence := loopDecisionFence{WorkspaceID: "w", ExecutionID: "e", IssueID: "i", CheckpointID: "c", GraphRevision: 1}
	id := executionbiz.RoleDispatchID("e", 1, string(role), "request")
	store.dispatches[id] = executionbiz.RoleDispatch{ID: id, Status: executionbiz.RoleDispatchPrepared, AgentTargetID: "local:codex", Model: "original", ReasoningEffort: "low"}
	changed := orchestratorprofilebiz.Assignment{AgentTargetID: "local:codex", Model: "changed", ReasoningEffort: "high"}
	result := service.dispatchRole(context.Background(), store, target, role, decision, "request", 1, changed, fence, "")
	if !errors.Is(result.Err, executionbiz.ErrRoleDispatchRejected) || len(target.launches) != 0 {
		t.Fatalf("retry result=%+v launches=%v", result, target.launches)
	}
}
