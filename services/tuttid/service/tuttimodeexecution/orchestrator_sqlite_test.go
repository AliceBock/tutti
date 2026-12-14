package tuttimodeexecution_test

import (
	"slices"
	"testing"

	workspaceissues "github.com/tutti-os/tutti/packages/workspace/issues"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	conformance "github.com/tutti-os/tutti/services/tuttid/service/tuttimodeexecution/conformance"
)

func TestAcceptedPlanPersistsExecutorDefaultsSQLite(t *testing.T) {
	ctx := t.Context()
	driver := newSQLiteConformanceDriver(t)
	plan := orchestratorRegressionPlan()
	plan.Tasks = append(plan.Tasks, conformance.Task{
		TaskID: "suggestion", Title: "Verify", PermissionModeID: "explicit-permissions",
		AgentTargetID: "local:claude-code", Model: "explicit-model",
	})
	executor := conformance.OrchestratorRoleAssignment{
		AgentTargetID: "local:codex", Model: "executor-model", ReasoningEffort: "high",
	}
	if err := driver.ConfigureOrchestratorProfile(ctx, conformance.OrchestratorProfile{
		WorkspaceID: plan.WorkspaceID,
		Roles:       map[string]conformance.OrchestratorRoleAssignment{"executor": executor},
	}); err != nil {
		t.Fatal(err)
	}
	issueID, err := driver.AcceptPlan(ctx, plan)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := driver.issues.GetIssueDetail(ctx, plan.WorkspaceID, issueID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Tasks) != 2 {
		t.Fatalf("persisted tasks = %#v", detail.Tasks)
	}
	for _, want := range []struct{ id, target, model, effort, permissions string }{
		{"implicit", executor.AgentTargetID, executor.Model, executor.ReasoningEffort, "task-permissions"},
		{"suggestion", executor.AgentTargetID, executor.Model, executor.ReasoningEffort, "explicit-permissions"},
	} {
		index := slices.IndexFunc(detail.Tasks, func(task workspaceissues.Task) bool { return task.TaskID == want.id })
		if index < 0 {
			t.Fatalf("task %q missing", want.id)
		}
		task := detail.Tasks[index]
		if task.AgentTargetID != want.target || task.Model != want.model ||
			task.ReasoningEffort != want.effort || task.PermissionModeID != want.permissions {
			t.Errorf("persisted task %q launch = %q/%q/%q/%q, want %q/%q/%q/%q",
				task.TaskID, task.AgentTargetID, task.Model, task.ReasoningEffort, task.PermissionModeID,
				want.target, want.model, want.effort, want.permissions)
		}
	}
}

func TestRoleRecoveryReusesObservedTurnSQLite(t *testing.T) {
	ctx := t.Context()
	driver := newSQLiteConformanceDriver(t)
	plan := orchestratorRegressionPlan()
	issueID, err := driver.AcceptPlan(ctx, plan)
	if err != nil {
		t.Fatal(err)
	}
	aggregate, err := driver.executions.GetByIssue(ctx, plan.WorkspaceID, issueID)
	if err != nil {
		t.Fatal(err)
	}
	const dispatchID, observedTurnID = "prepared-recovery", "existing-host-turn"
	sessionID := executionbiz.RoleDispatchSessionID(dispatchID)
	dispatch, err := driver.store.AdmitTuttiModeRoleDispatch(ctx, executionbiz.RoleDispatchAdmission{
		DispatchID: dispatchID, WorkspaceID: plan.WorkspaceID, IssueID: issueID,
		ExecutionID: aggregate.Execution.ID, CheckpointID: aggregate.Execution.ActiveCheckpointID,
		GraphRevision: aggregate.Execution.GraphRevision, Round: 1, Role: "repair_planner",
		AgentTargetID: "local:codex", Decision: executionbiz.LoopDecisionDirectRepair,
		SessionID: sessionID, ClientSubmitID: executionbiz.RoleDispatchClientSubmitID(dispatchID),
		Now: driver.clock.Now(),
	})
	if err != nil || dispatch.Status != executionbiz.RoleDispatchPrepared {
		t.Fatalf("seed prepared dispatch = %#v, error = %v", dispatch, err)
	}
	driver.roleTarget.observations = map[string]executionbiz.RoleSessionObservation{
		sessionID: {Found: true, TurnID: observedTurnID, Settled: true},
	}
	for attempt := 1; attempt <= 2; attempt++ {
		if err := driver.executions.RecoverRoleDispatches(ctx, plan.WorkspaceID); err != nil {
			t.Fatalf("recovery %d: %v", attempt, err)
		}
		stored, err := driver.store.GetTuttiModeRoleDispatch(ctx, plan.WorkspaceID, dispatchID)
		if err != nil || stored.Status != executionbiz.RoleDispatchSettled ||
			stored.SessionID != sessionID || stored.TurnID != observedTurnID {
			t.Fatalf("recovery %d stored dispatch = %#v, error = %v", attempt, stored, err)
		}
		if got := driver.RoleDispatchLaunches(); len(got) != 0 {
			t.Fatalf("recovery %d launched an extra role: %#v", attempt, got)
		}
	}
}

func orchestratorRegressionPlan() conformance.AcceptPlanInput {
	return conformance.AcceptPlanInput{
		WorkspaceID: "workspace-materialization", WorkflowID: "orchestrator-regression",
		RevisionID: "orchestrator-regression-revision", CheckpointID: "orchestrator-regression-review",
		SourceSessionID: "orchestrator-regression-source", TopicID: "default",
		Title: "Orchestrator regression", Content: "Execute the accepted plan.",
		Tasks: []conformance.Task{{TaskID: "implicit", Title: "Implement", PermissionModeID: "task-permissions"}},
	}
}
