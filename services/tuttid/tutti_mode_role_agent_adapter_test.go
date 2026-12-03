package main

import (
	"context"
	"testing"

	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	agentservice "github.com/tutti-os/tutti/services/tuttid/service/agent"
)

func TestTuttiModeRoleAdapterCreatesHiddenRepairSession(t *testing.T) {
	creator := &recordingReviewerSessionCreator{
		result: agentservice.CreateSessionResult{TurnID: "role-turn-1"},
	}
	launch := executionbiz.RoleLaunch{
		WorkspaceID: "workspace-1", IssueID: "issue-1", ExecutionID: "execution-1",
		DispatchID: "dispatch-1", Role: "repair_planner", Decision: "direct_repair",
		Round: 1, AgentTargetID: "local:codex", Model: "gpt-5.1",
		ReasoningEffort: "high", SessionID: "role-session-1",
		ClientSubmitID: "tutti-role-dispatch:dispatch-1",
		Prompt:         "Repair the findings.",
		Cwd:            "/worktrees/tutti-plan",
	}
	delivery, err := (tuttiModeRoleAgentAdapter{Sessions: creator}).
		ExecuteRole(context.Background(), launch)
	if err != nil {
		t.Fatalf("ExecuteRole() error = %v", err)
	}
	if delivery.CanonicalSessionID != launch.SessionID ||
		delivery.CanonicalTurnID != "role-turn-1" {
		t.Fatalf("delivery = %#v", delivery)
	}
	if creator.input.AgentTargetID != "local:codex" ||
		creator.input.Model == nil || *creator.input.Model != "gpt-5.1" ||
		creator.input.ReasoningEffort == nil ||
		*creator.input.ReasoningEffort != "high" ||
		creator.input.Cwd == nil || *creator.input.Cwd != "/worktrees/tutti-plan" {
		t.Fatalf("role session input = %#v", creator.input)
	}
	if creator.input.Visible == nil || *creator.input.Visible {
		t.Fatalf("role session must stay hidden: %#v", creator.input.Visible)
	}
	if creator.input.PermissionModeID != nil || creator.input.StrictPermissionMode {
		t.Fatalf("repair session must not force a read-only mode: %#v", creator.input)
	}
	if len(creator.input.AgentTools) != 1 || creator.input.AgentTools[0] != "shell" {
		t.Fatalf("role tools = %#v", creator.input.AgentTools)
	}
	if creator.input.Metadata["tuttiModeRoleDispatch"] != true ||
		creator.input.Metadata["tuttiModeRoleDispatchId"] != "dispatch-1" ||
		creator.input.Metadata["tuttiModeRoleDispatchRole"] != "repair_planner" {
		t.Fatalf("role metadata = %#v", creator.input.Metadata)
	}
}

func TestTuttiModeRoleAdapterForcesReadOnlyArchitectureSession(t *testing.T) {
	creator := &recordingReviewerSessionCreator{
		result: agentservice.CreateSessionResult{TurnID: "role-turn-2"},
	}
	_, err := (tuttiModeRoleAgentAdapter{Sessions: creator}).ExecuteRole(
		context.Background(),
		executionbiz.RoleLaunch{
			WorkspaceID: "workspace-1", IssueID: "issue-1",
			DispatchID: "dispatch-2", Role: "architecture_advisor",
			Decision: "architecture_then_repair", Round: 1,
			AgentTargetID: "local:claude-code", SessionID: "role-session-2",
			ClientSubmitID: "tutti-role-dispatch:dispatch-2",
			Prompt:         "Decompose the structure.", ReadOnly: true,
		},
	)
	if err != nil {
		t.Fatalf("ExecuteRole() error = %v", err)
	}
	if creator.input.PermissionModeID == nil ||
		*creator.input.PermissionModeID != "read-only" ||
		!creator.input.StrictPermissionMode {
		t.Fatalf("architecture session authority = %#v", creator.input)
	}
}
