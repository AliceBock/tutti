package workspace

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	workspaceissues "github.com/tutti-os/tutti/packages/workspace/issues"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	executionservice "github.com/tutti-os/tutti/services/tuttid/service/tuttimodeexecution"
)

func TestSQLiteStoreRoleDispatchLifecycle(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	store, err := OpenSQLiteStore(filepath.Join(t.TempDir(), "role-dispatch.sqlite"))
	if err != nil {
		t.Fatalf("OpenSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	const workspaceID, workflowID, sourceID = "ws-role", "workflow-role", "source-role"
	prepareTuttiModeExecutionWorkspace(t, store, workspaceID, workflowID, sourceID, now)
	issues := workspaceissues.Service{Store: store, Clock: func() time.Time { return now }}
	issue, tasks := prepareTuttiModeIssueGraph(t, issues, workspaceID, workflowID, sourceID)
	executions := &executionservice.Service{
		Store: store, Clock: func() time.Time { return now },
	}
	createdIssue, _, aggregate, err := executions.Materialize(ctx, executionservice.MaterializeInput{
		Issue: issue, Tasks: tasks, WorkflowID: workflowID,
	})
	if err != nil {
		t.Fatalf("Materialize() error = %v", err)
	}
	checkpointID := aggregate.Execution.ActiveCheckpointID
	if checkpointID == "" && len(aggregate.Checkpoints) > 0 {
		checkpointID = aggregate.Checkpoints[0].ID
	}
	admission := executionbiz.RoleDispatchAdmission{
		DispatchID:    executionbiz.RoleDispatchID(aggregate.Execution.ID, 1, "repair_planner", "request-1"),
		WorkspaceID:   workspaceID,
		ExecutionID:   aggregate.Execution.ID,
		IssueID:       createdIssue.IssueID,
		CheckpointID:  checkpointID,
		GraphRevision: aggregate.Execution.GraphRevision,
		Round:         1,
		Role:          "repair_planner",
		Decision:      executionbiz.LoopDecisionDirectRepair,
		AgentTargetID: "local:codex",
		SessionID:     executionbiz.RoleDispatchSessionID(executionbiz.RoleDispatchID(aggregate.Execution.ID, 1, "repair_planner", "request-1")),
		ClientSubmitID: executionbiz.RoleDispatchClientSubmitID(
			executionbiz.RoleDispatchID(aggregate.Execution.ID, 1, "repair_planner", "request-1"),
		),
		Now: now,
	}
	dispatch, err := store.AdmitTuttiModeRoleDispatch(ctx, admission)
	if err != nil {
		t.Fatalf("AdmitTuttiModeRoleDispatch() error = %v", err)
	}
	if dispatch.Status != executionbiz.RoleDispatchPrepared || dispatch.ID == "" {
		t.Fatalf("prepared dispatch = %#v", dispatch)
	}
	replayed, err := store.AdmitTuttiModeRoleDispatch(ctx, admission)
	if err != nil || replayed.ID != dispatch.ID ||
		replayed.Status != executionbiz.RoleDispatchPrepared {
		t.Fatalf("replayed admit = %#v, error = %v", replayed, err)
	}
	preparedList, err := store.ListPreparedTuttiModeRoleDispatches(ctx, workspaceID)
	if err != nil || len(preparedList) != 1 || preparedList[0].ID != dispatch.ID {
		t.Fatalf("prepared role dispatches = %#v, error = %v", preparedList, err)
	}
	if err := store.MarkTuttiModeRoleDispatchDispatched(
		ctx, workspaceID, dispatch.ID, admission.SessionID, "role-turn-1", now,
	); err != nil {
		t.Fatalf("MarkTuttiModeRoleDispatchDispatched() error = %v", err)
	}
	if preparedList, err := store.ListPreparedTuttiModeRoleDispatches(ctx, workspaceID); err != nil || len(preparedList) != 0 {
		t.Fatalf("prepared role dispatches after dispatch = %#v, error = %v", preparedList, err)
	}
	settled, changed, err := store.MarkTuttiModeRoleDispatchSettled(
		ctx, workspaceID, admission.SessionID, "role-turn-1", now,
	)
	if err != nil || !changed || settled.Status != executionbiz.RoleDispatchSettled {
		t.Fatalf("settled dispatch = %#v, changed = %v, error = %v", settled, changed, err)
	}
	if _, changed, err := store.MarkTuttiModeRoleDispatchSettled(
		ctx, workspaceID, admission.SessionID, "role-turn-1", now,
	); err != nil || changed {
		t.Fatalf("second settle changed = %v, error = %v", changed, err)
	}
	if err := store.MarkTuttiModeRoleDispatchDispatched(
		ctx, workspaceID, dispatch.ID, admission.SessionID, "role-turn-1", now,
	); err != nil {
		t.Fatalf("idempotent dispatch mark error = %v", err)
	}
	if err := store.FailTuttiModeRoleDispatch(
		ctx, workspaceID, dispatch.ID, "late failure", now,
	); err != nil {
		t.Fatalf("FailTuttiModeRoleDispatch() error = %v", err)
	}
	current, err := store.GetTuttiModeRoleDispatch(ctx, workspaceID, dispatch.ID)
	if err != nil || current.Status != executionbiz.RoleDispatchSettled {
		t.Fatalf("current dispatch = %#v, error = %v", current, err)
	}
}

type roleDispatchTestExecution struct {
	store         *SQLiteStore
	now           time.Time
	workspaceID   string
	issueID       string
	executionID   string
	checkpointID  string
	graphRevision int64
}

func prepareRoleDispatchTestExecution(t *testing.T) roleDispatchTestExecution {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	store, err := OpenSQLiteStore(filepath.Join(t.TempDir(), "role-dispatch-id.sqlite"))
	if err != nil {
		t.Fatalf("OpenSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	const workspaceID, workflowID, sourceID = "ws-role-id", "workflow-role-id", "source-role-id"
	prepareTuttiModeExecutionWorkspace(t, store, workspaceID, workflowID, sourceID, now)
	issues := workspaceissues.Service{Store: store, Clock: func() time.Time { return now }}
	issue, tasks := prepareTuttiModeIssueGraph(t, issues, workspaceID, workflowID, sourceID)
	executions := &executionservice.Service{
		Store: store, Clock: func() time.Time { return now },
	}
	createdIssue, _, aggregate, err := executions.Materialize(ctx, executionservice.MaterializeInput{
		Issue: issue, Tasks: tasks, WorkflowID: workflowID,
	})
	if err != nil {
		t.Fatalf("Materialize() error = %v", err)
	}
	checkpointID := aggregate.Execution.ActiveCheckpointID
	if checkpointID == "" && len(aggregate.Checkpoints) > 0 {
		checkpointID = aggregate.Checkpoints[0].ID
	}
	return roleDispatchTestExecution{
		store: store, now: now, workspaceID: workspaceID,
		issueID: createdIssue.IssueID, executionID: aggregate.Execution.ID,
		checkpointID: checkpointID, graphRevision: aggregate.Execution.GraphRevision,
	}
}

func TestSQLiteStoreRoleDispatchPreservesAdmittedDispatchID(t *testing.T) {
	fixture := prepareRoleDispatchTestExecution(t)
	dispatchID := "role-service-owned-dispatch"
	admission := executionbiz.RoleDispatchAdmission{
		DispatchID:     dispatchID,
		WorkspaceID:    fixture.workspaceID,
		ExecutionID:    fixture.executionID,
		IssueID:        fixture.issueID,
		CheckpointID:   fixture.checkpointID,
		GraphRevision:  fixture.graphRevision,
		Round:          1,
		Role:           "repair_planner",
		Decision:       executionbiz.LoopDecisionDirectRepair,
		AgentTargetID:  "local:codex",
		SessionID:      executionbiz.RoleDispatchSessionID(dispatchID),
		ClientSubmitID: executionbiz.RoleDispatchClientSubmitID(dispatchID),
		Now:            fixture.now,
	}
	dispatch, err := fixture.store.AdmitTuttiModeRoleDispatch(
		context.Background(), admission,
	)
	if err != nil {
		t.Fatalf("AdmitTuttiModeRoleDispatch() error = %v", err)
	}
	if dispatch.ID != admission.DispatchID {
		t.Fatalf("dispatch id = %q, want admitted %q", dispatch.ID, admission.DispatchID)
	}
	if got := executionbiz.RoleDispatchSessionID(dispatch.ID); got != dispatch.SessionID {
		t.Fatalf("session id = %q, want derived %q", dispatch.SessionID, got)
	}
}

func TestSQLiteStoreRoleDispatchDerivesDispatchIDWhenAbsent(t *testing.T) {
	fixture := prepareRoleDispatchTestExecution(t)
	const requestID = "legacy-request"
	wantDispatchID := executionbiz.RoleDispatchID(
		fixture.executionID, 1, "repair_planner", requestID,
	)
	admission := executionbiz.RoleDispatchAdmission{
		WorkspaceID:    fixture.workspaceID,
		ExecutionID:    fixture.executionID,
		IssueID:        fixture.issueID,
		CheckpointID:   fixture.checkpointID,
		GraphRevision:  fixture.graphRevision,
		Round:          1,
		Role:           "repair_planner",
		Decision:       executionbiz.LoopDecisionDirectRepair,
		AgentTargetID:  "local:codex",
		SessionID:      executionbiz.RoleDispatchSessionID(wantDispatchID),
		ClientSubmitID: requestID,
		Now:            fixture.now,
	}
	dispatch, err := fixture.store.AdmitTuttiModeRoleDispatch(
		context.Background(), admission,
	)
	if err != nil {
		t.Fatalf("AdmitTuttiModeRoleDispatch() error = %v", err)
	}
	if dispatch.ID != wantDispatchID {
		t.Fatalf("dispatch id = %q, want derived %q", dispatch.ID, wantDispatchID)
	}
	if got := executionbiz.RoleDispatchSessionID(dispatch.ID); got != dispatch.SessionID {
		t.Fatalf("session id = %q, want derived %q", dispatch.SessionID, got)
	}
}
