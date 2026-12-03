package main

import (
	"context"
	"testing"

	agentactivitybiz "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	workflowbiz "github.com/tutti-os/tutti/services/tuttid/biz/workspaceworkflow"
)

type reviewTargetExecutionReader struct {
	aggregate executionbiz.Aggregate
	err       error
}

func (reader reviewTargetExecutionReader) GetByIssue(
	context.Context, string, string,
) (executionbiz.Aggregate, error) {
	return reader.aggregate, reader.err
}

type reviewTargetWorkflowReader struct {
	currentRevisionID string
	err               error
}

func (reader reviewTargetWorkflowReader) GetWorkspaceWorkflowSnapshot(
	context.Context, string, string,
) (workflowbiz.Snapshot, error) {
	return workflowbiz.Snapshot{
		Workflow: workflowbiz.Workflow{CurrentRevisionID: reader.currentRevisionID},
	}, reader.err
}

func TestTuttiModeReviewTargetResolverCarriesSettledTarget(t *testing.T) {
	resolver := tuttiModeReviewTargetResolver{
		Executions: reviewTargetExecutionReader{aggregate: executionbiz.Aggregate{
			Execution: executionbiz.Execution{
				WorkflowID: "workflow-1", SourceSessionID: "session-1",
			},
		}},
		Workflows: reviewTargetWorkflowReader{currentRevisionID: "revision-3"},
		Host: reviewerAdapterHost{session: agentactivitybiz.Session{
			ID: "session-1", Cwd: "/repo",
			InternalRuntimeContext: map[string]any{
				"isolation": map[string]any{
					"worktreePath": "/repo/.worktrees/session-1",
					"baseCommit":   "8d117dc",
				},
			},
		}},
	}
	binding, err := resolver.ResolveReviewTarget(
		context.Background(), "workspace-1", "issue-1",
	)
	if err != nil {
		t.Fatalf("ResolveReviewTarget() error = %v", err)
	}
	if binding.PlanRevisionID != "revision-3" ||
		binding.BaselineRef != "8d117dc" ||
		binding.WorktreePath != "/repo/.worktrees/session-1" {
		t.Fatalf("binding = %#v", binding)
	}
}

func TestTuttiModeReviewTargetResolverFallsBackToSessionCwd(t *testing.T) {
	resolver := tuttiModeReviewTargetResolver{
		Executions: reviewTargetExecutionReader{aggregate: executionbiz.Aggregate{
			Execution: executionbiz.Execution{SourceSessionID: "session-1"},
		}},
		Host: reviewerAdapterHost{session: agentactivitybiz.Session{
			ID: "session-1", Cwd: "/repo",
		}},
	}
	binding, err := resolver.ResolveReviewTarget(
		context.Background(), "workspace-1", "issue-1",
	)
	if err != nil {
		t.Fatalf("ResolveReviewTarget() error = %v", err)
	}
	if binding.WorktreePath != "/repo" || binding.BaselineRef != "" ||
		binding.PlanRevisionID != "" {
		t.Fatalf("binding = %#v", binding)
	}
}

func TestTuttiModeReviewTargetResolverDegradesWhenLookupsFail(t *testing.T) {
	resolver := tuttiModeReviewTargetResolver{
		Executions: reviewTargetExecutionReader{
			err: context.DeadlineExceeded,
		},
	}
	binding, err := resolver.ResolveReviewTarget(
		context.Background(), "workspace-1", "issue-1",
	)
	if err != nil {
		t.Fatalf("ResolveReviewTarget() error = %v", err)
	}
	if binding.PlanRevisionID != "" || binding.BaselineRef != "" ||
		binding.WorktreePath != "" {
		t.Fatalf("binding = %#v, want a degraded empty binding", binding)
	}
}
