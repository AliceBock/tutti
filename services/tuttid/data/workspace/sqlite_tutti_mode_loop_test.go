package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	workspaceissues "github.com/tutti-os/tutti/packages/workspace/issues"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	executionservice "github.com/tutti-os/tutti/services/tuttid/service/tuttimodeexecution"
)

func TestSQLiteStoreLoopStateAndDecisionGate(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store, err := OpenSQLiteStore(filepath.Join(t.TempDir(), "loop.sqlite"))
	if err != nil {
		t.Fatalf("OpenSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	const workspaceID, workflowID, sourceID = "ws-loop", "workflow-loop", "source-loop"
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
	revision := aggregate.Execution.GraphRevision

	recordVerdict := func(verdict executionbiz.GoalReviewVerdict, settings executionbiz.LoopSettings) {
		t.Helper()
		tx, err := store.writeDB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatalf("BeginTx() error = %v", err)
		}
		defer func() { _ = tx.Rollback() }()
		if err := recordVerdictLoopStateTx(
			ctx, tx, workspaceID, aggregate.Execution.ID, verdict, settings, now,
		); err != nil {
			t.Fatalf("recordVerdictLoopStateTx() error = %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit loop state error = %v", err)
		}
	}

	settings := executionbiz.LoopSettings{
		MaxRounds: 2, ExecutionMode: "single_agent",
		GateMode: "confirm_each_transition",
	}
	recordVerdict(executionbiz.GoalReviewVerdictMoreWork, settings)
	state, found, err := store.GetTuttiModeLoopState(ctx, workspaceID, createdIssue.IssueID)
	if err != nil || !found {
		t.Fatalf("GetTuttiModeLoopState() = found %v, err %v", found, err)
	}
	if state.CurrentRound != 0 || state.MaxRounds != 2 ||
		state.LastVerdict != executionbiz.GoalReviewVerdictMoreWork ||
		state.PendingGate != executionbiz.GateKindReviewVerdict {
		t.Fatalf("state after verdict = %#v", state)
	}

	decision := executionbiz.LoopDecisionAdmission{
		WorkspaceID: workspaceID, IssueID: createdIssue.IssueID,
		CheckpointID: checkpointID, ExpectedGraphRevision: revision,
		RequestID: "loop-decision-1", InputSHA256: strings64("1"),
		ActorID: "local-daemon-operator", Decision: executionbiz.LoopDecisionArchitectureThenRepair,
		Now: now,
	}
	result, err := store.AdmitTuttiModeLoopDecision(ctx, decision)
	if err != nil {
		t.Fatalf("AdmitTuttiModeLoopDecision() error = %v", err)
	}
	if result.Round != 1 || result.Decision != executionbiz.LoopDecisionArchitectureThenRepair {
		t.Fatalf("decision result = %#v", result)
	}
	replay, err := store.AdmitTuttiModeLoopDecision(ctx, decision)
	if err != nil || !replay.Replayed || replay.Round != 1 {
		t.Fatalf("decision replay = %#v, err %v", replay, err)
	}
	state, _, _ = store.GetTuttiModeLoopState(ctx, workspaceID, createdIssue.IssueID)
	if state.PendingGate != executionbiz.GateKindNone || state.CurrentRound != 1 {
		t.Fatalf("state after decision = %#v", state)
	}

	// A decision without a pending gate is rejected.
	if _, err := store.AdmitTuttiModeLoopDecision(ctx, executionbiz.LoopDecisionAdmission{
		WorkspaceID: workspaceID, IssueID: createdIssue.IssueID,
		CheckpointID: checkpointID, ExpectedGraphRevision: revision,
		RequestID: "loop-decision-2", InputSHA256: strings64("2"),
		ActorID: "local-daemon-operator", Decision: executionbiz.LoopDecisionDirectRepair,
		Now: now,
	}); !errors.Is(err, executionbiz.ErrLoopDecisionRejected) {
		t.Fatalf("decision without gate error = %v", err)
	}

	// The cap is reached after a second repair round.
	recordVerdict(executionbiz.GoalReviewVerdictMoreWork, settings)
	state, _, _ = store.GetTuttiModeLoopState(ctx, workspaceID, createdIssue.IssueID)
	if state.PendingGate != executionbiz.GateKindReviewVerdict {
		t.Fatalf("state before cap = %#v", state)
	}
	if _, err := store.AdmitTuttiModeLoopDecision(ctx, executionbiz.LoopDecisionAdmission{
		WorkspaceID: workspaceID, IssueID: createdIssue.IssueID,
		CheckpointID: checkpointID, ExpectedGraphRevision: revision,
		RequestID: "loop-decision-3", InputSHA256: strings64("3"),
		ActorID: "local-daemon-operator", Decision: executionbiz.LoopDecisionDirectRepair,
		Now: now,
	}); err != nil {
		t.Fatalf("second repair decision error = %v", err)
	}
	recordVerdict(executionbiz.GoalReviewVerdictMoreWork, settings)
	state, _, _ = store.GetTuttiModeLoopState(ctx, workspaceID, createdIssue.IssueID)
	if state.PendingGate != executionbiz.GateKindCapReached || state.CurrentRound != 2 {
		t.Fatalf("state at cap = %#v", state)
	}
	if _, err := store.AdmitTuttiModeLoopDecision(ctx, executionbiz.LoopDecisionAdmission{
		WorkspaceID: workspaceID, IssueID: createdIssue.IssueID,
		CheckpointID: checkpointID, ExpectedGraphRevision: revision,
		RequestID: "loop-decision-4", InputSHA256: strings64("4"),
		ActorID: "local-daemon-operator", Decision: executionbiz.LoopDecisionDirectRepair,
		Now: now,
	}); !errors.Is(err, executionbiz.ErrLoopDecisionRejected) {
		t.Fatalf("repair decision at cap error = %v, want rejection", err)
	}
	stopped, err := store.AdmitTuttiModeLoopDecision(ctx, executionbiz.LoopDecisionAdmission{
		WorkspaceID: workspaceID, IssueID: createdIssue.IssueID,
		CheckpointID: checkpointID, ExpectedGraphRevision: revision,
		RequestID: "loop-decision-5", InputSHA256: strings64("5"),
		ActorID: "local-daemon-operator", Decision: executionbiz.LoopDecisionStopForManual,
		Now: now,
	})
	if err != nil || stopped.Round != 2 ||
		stopped.Decision != executionbiz.LoopDecisionStopForManual {
		t.Fatalf("stop decision = %#v, err %v", stopped, err)
	}

	// A satisfied verdict closes the gate.
	recordVerdict(executionbiz.GoalReviewVerdictSatisfied, settings)
	state, _, _ = store.GetTuttiModeLoopState(ctx, workspaceID, createdIssue.IssueID)
	if state.PendingGate != executionbiz.GateKindNone ||
		state.LastVerdict != executionbiz.GoalReviewVerdictSatisfied {
		t.Fatalf("state after satisfied verdict = %#v", state)
	}

	// A mid-loop profile change applies on the very next verdict.
	recordVerdict(executionbiz.GoalReviewVerdictMoreWork, executionbiz.LoopSettings{
		MaxRounds: 1, ExecutionMode: "single_agent",
		GateMode: "confirm_each_transition",
	})
	state, _, _ = store.GetTuttiModeLoopState(ctx, workspaceID, createdIssue.IssueID)
	if state.MaxRounds != 1 || state.PendingGate != executionbiz.GateKindCapReached {
		t.Fatalf("state after live cap change = %#v", state)
	}
}

func TestSQLiteStoreLoopDecisionFencesSourceSession(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	store, err := OpenSQLiteStore(filepath.Join(t.TempDir(), "loop-fence.sqlite"))
	if err != nil {
		t.Fatalf("OpenSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	const workspaceID, workflowID, sourceID = "ws-loop-fence", "workflow-loop-fence", "source-loop-fence"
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
	recordVerdict := func() {
		t.Helper()
		tx, err := store.writeDB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatalf("BeginTx() error = %v", err)
		}
		defer func() { _ = tx.Rollback() }()
		if err := recordVerdictLoopStateTx(
			ctx, tx, workspaceID, aggregate.Execution.ID,
			executionbiz.GoalReviewVerdictMoreWork,
			executionbiz.LoopSettings{MaxRounds: 2},
			now,
		); err != nil {
			t.Fatalf("recordVerdictLoopStateTx() error = %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit verdict error = %v", err)
		}
	}
	admission := func(requestID string, sourceSessionID string) executionbiz.LoopDecisionAdmission {
		return executionbiz.LoopDecisionAdmission{
			SourceSessionID:       sourceSessionID,
			WorkspaceID:           workspaceID,
			IssueID:               createdIssue.IssueID,
			CheckpointID:          checkpointID,
			ExpectedGraphRevision: aggregate.Execution.GraphRevision,
			RequestID:             requestID,
			InputSHA256:           strings64("a"),
			ActorID:               "agent",
			Decision:              executionbiz.LoopDecisionDirectRepair,
			Now:                   now,
		}
	}
	recordVerdict()
	if _, err := store.AdmitTuttiModeLoopDecision(
		ctx, admission("foreign-1", "foreign-session"),
	); !errors.Is(err, executionbiz.ErrLoopDecisionRejected) {
		t.Fatalf("foreign decision error = %v, want rejection", err)
	}
	if _, err := store.AdmitTuttiModeLoopDecision(
		ctx, admission("owner-1", sourceID),
	); err != nil {
		t.Fatalf("owner decision error = %v", err)
	}
	recordVerdict()
	if _, err := store.AdmitTuttiModeLoopDecision(
		ctx, admission("operator-1", ""),
	); err != nil {
		t.Fatalf("operator decision without source fence error = %v", err)
	}
}
