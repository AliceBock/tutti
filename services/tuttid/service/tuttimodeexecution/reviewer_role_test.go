package tuttimodeexecution

import (
	"context"
	"errors"
	"testing"

	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
)

type reviewerRoleResolverStub struct {
	assignment orchestratorprofilebiz.Assignment
	ok         bool
	err        error
	calls      int
	workspace  string
}

func (stub *reviewerRoleResolverStub) ResolveReviewerAssignment(
	_ context.Context,
	workspaceID string,
) (orchestratorprofilebiz.Assignment, bool, error) {
	stub.calls++
	stub.workspace = workspaceID
	return stub.assignment, stub.ok, stub.err
}

func TestApplyReviewerRoleOverridesConfiguredAssignment(t *testing.T) {
	resolver := &reviewerRoleResolverStub{
		assignment: orchestratorprofilebiz.Assignment{
			AgentTargetID: "local:codex", Model: "gpt-5.1",
			ReasoningEffort: "high",
		},
		ok: true,
	}
	launch := ReviewerLaunch{
		WorkspaceID: "workspace-1", AgentTargetID: "local:dsh",
	}
	if err := (Service{ReviewerRoles: resolver}).applyReviewerRole(
		context.Background(), &launch,
	); err != nil {
		t.Fatalf("applyReviewerRole() error = %v", err)
	}
	if launch.AgentTargetID != "local:codex" || launch.Model != "gpt-5.1" ||
		launch.ReasoningEffort != "high" {
		t.Fatalf("launch = %#v", launch)
	}
	if resolver.calls != 1 || resolver.workspace != "workspace-1" {
		t.Fatalf("resolver calls = %d/%q", resolver.calls, resolver.workspace)
	}
}

func TestApplyReviewerRoleKeepsExecutionSnapshotWhenUnassigned(t *testing.T) {
	launch := ReviewerLaunch{
		WorkspaceID: "workspace-1", AgentTargetID: "local:dsh",
	}
	if err := (Service{ReviewerRoles: &reviewerRoleResolverStub{ok: false}}).
		applyReviewerRole(context.Background(), &launch); err != nil {
		t.Fatalf("applyReviewerRole() error = %v", err)
	}
	if launch.AgentTargetID != "local:dsh" || launch.Model != "" {
		t.Fatalf("launch = %#v", launch)
	}
}

func TestApplyReviewerRolePropagatesResolutionFailure(t *testing.T) {
	want := errors.New("profile unavailable")
	launch := ReviewerLaunch{WorkspaceID: "workspace-1"}
	err := (Service{ReviewerRoles: &reviewerRoleResolverStub{err: want}}).
		applyReviewerRole(context.Background(), &launch)
	if !errors.Is(err, want) {
		t.Fatalf("applyReviewerRole() error = %v, want %v", err, want)
	}
}
