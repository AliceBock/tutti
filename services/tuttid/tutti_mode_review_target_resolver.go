package main

import (
	"context"
	"encoding/json"
	"strings"

	agenthost "github.com/tutti-os/tutti/packages/agent/host"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	workflowbiz "github.com/tutti-os/tutti/services/tuttid/biz/workspaceworkflow"
	tuttimodeexecutionservice "github.com/tutti-os/tutti/services/tuttid/service/tuttimodeexecution"
)

const sessionIsolationRuntimeContextKey = "isolation"

type tuttiModeReviewTargetExecutionReader interface {
	GetByIssue(context.Context, string, string) (executionbiz.Aggregate, error)
}

type tuttiModeReviewTargetWorkflowReader interface {
	GetWorkspaceWorkflowSnapshot(
		context.Context, string, string,
	) (workflowbiz.Snapshot, error)
}

// tuttiModeReviewTargetResolver resolves the settled round's plan revision,
// baseline, and worktree for the read-only Goal Review prompt. Every lookup is
// best-effort: a missing workflow, Session, or isolation record degrades to a
// partial binding instead of blocking review delivery.
type tuttiModeReviewTargetResolver struct {
	Executions tuttiModeReviewTargetExecutionReader
	Host       tuttiModeMainWakeHost
	Workflows  tuttiModeReviewTargetWorkflowReader
}

func (resolver tuttiModeReviewTargetResolver) ResolveReviewTarget(
	ctx context.Context,
	workspaceID string,
	issueID string,
) (tuttimodeexecutionservice.ReviewTargetBinding, error) {
	var binding tuttimodeexecutionservice.ReviewTargetBinding
	if resolver.Executions == nil {
		return binding, nil
	}
	aggregate, err := resolver.Executions.GetByIssue(ctx, workspaceID, issueID)
	if err != nil {
		return binding, nil
	}
	workflowID := strings.TrimSpace(aggregate.Execution.WorkflowID)
	if workflowID != "" && resolver.Workflows != nil {
		if snapshot, readErr := resolver.Workflows.GetWorkspaceWorkflowSnapshot(
			ctx, workspaceID, workflowID,
		); readErr == nil {
			binding.PlanRevisionID = strings.TrimSpace(
				snapshot.Workflow.CurrentRevisionID,
			)
		}
	}
	sourceSessionID := strings.TrimSpace(aggregate.Execution.SourceSessionID)
	if sourceSessionID == "" || resolver.Host == nil {
		return binding, nil
	}
	result, err := resolver.Host.GetSession(ctx, agenthost.SessionRef{
		WorkspaceID: workspaceID, AgentSessionID: sourceSessionID,
	})
	if err != nil {
		return binding, nil
	}
	binding.WorktreePath = strings.TrimSpace(result.Canonical.Cwd)
	isolation := sessionIsolationRecord(result.Canonical.InternalRuntimeContext)
	if isolation == nil {
		return binding, nil
	}
	if path := strings.TrimSpace(isolation.WorktreePath); path != "" {
		binding.WorktreePath = path
	}
	binding.BaselineRef = strings.TrimSpace(isolation.BaseCommit)
	return binding, nil
}

type tuttiModeSessionIsolation struct {
	WorktreePath string `json:"worktreePath"`
	BaseCommit   string `json:"baseCommit"`
}

func sessionIsolationRecord(
	runtimeContext map[string]any,
) *tuttiModeSessionIsolation {
	if runtimeContext == nil {
		return nil
	}
	raw, ok := runtimeContext[sessionIsolationRuntimeContextKey]
	if !ok || raw == nil {
		return nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var isolation tuttiModeSessionIsolation
	if err := json.Unmarshal(encoded, &isolation); err != nil {
		return nil
	}
	if strings.TrimSpace(isolation.WorktreePath) == "" &&
		strings.TrimSpace(isolation.BaseCommit) == "" {
		return nil
	}
	return &isolation
}

var _ tuttimodeexecutionservice.ReviewTargetResolver = tuttiModeReviewTargetResolver{}
