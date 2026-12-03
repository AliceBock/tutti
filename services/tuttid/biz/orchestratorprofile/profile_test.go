package orchestratorprofile

import (
	"errors"
	"testing"
)

func TestNormalizeAppliesDefaultsAndTrims(t *testing.T) {
	profile, err := Normalize(Profile{
		WorkspaceID: "  workspace-1  ",
		Roles: map[Role]Assignment{
			RolePlanner:  {AgentTargetID: "  codex  ", Model: " gpt-5 "},
			RoleReviewer: {AgentTargetID: "antigravity", ReasoningEffort: " high "},
		},
	})
	if err != nil {
		t.Fatalf("Normalize() error = %v", err)
	}
	if profile.WorkspaceID != "workspace-1" ||
		profile.ExecutionMode != ExecutionModeSingleAgent ||
		profile.MaxLoopRounds != DefaultMaxLoopRounds ||
		profile.GateMode != GateModeConfirmEachTransition {
		t.Fatalf("Normalize() profile = %#v", profile)
	}
	if got := profile.Roles[RolePlanner]; got.AgentTargetID != "codex" || got.Model != "gpt-5" {
		t.Fatalf("planner assignment = %#v", got)
	}
	if got := profile.Roles[RoleReviewer]; got.ReasoningEffort != "high" {
		t.Fatalf("reviewer assignment = %#v", got)
	}
}

func TestNormalizeRejectsInvalidProfiles(t *testing.T) {
	tests := []struct {
		name    string
		profile Profile
	}{
		{"missing workspace", Profile{WorkspaceID: " "}},
		{"unknown execution mode", Profile{WorkspaceID: "w", ExecutionMode: "parallel"}},
		{"unknown gate mode", Profile{WorkspaceID: "w", GateMode: "always"}},
		{"zero rounds", Profile{WorkspaceID: "w", MaxLoopRounds: -1}},
		{"rounds above cap", Profile{WorkspaceID: "w", MaxLoopRounds: MaxMaxLoopRounds + 1}},
		{"unknown role", Profile{WorkspaceID: "w", Roles: map[Role]Assignment{"observer": {AgentTargetID: "codex"}}}},
		{"model without target", Profile{WorkspaceID: "w", Roles: map[Role]Assignment{RoleExecutor: {Model: "gpt-5"}}}},
		{"effort without target", Profile{WorkspaceID: "w", Roles: map[Role]Assignment{RoleExecutor: {ReasoningEffort: "high"}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Normalize(test.profile); !errors.Is(err, ErrInvalidProfile) {
				t.Fatalf("Normalize() error = %v, want ErrInvalidProfile", err)
			}
		})
	}
}

func TestReviewerAssignmentRequiresBoundTarget(t *testing.T) {
	profile := Empty("w")
	if _, ok := profile.ReviewerAssignment(); ok {
		t.Fatal("empty profile must not resolve a reviewer")
	}
	profile.Roles[RoleReviewer] = Assignment{AgentTargetID: "codex", Model: "gpt-5"}
	assignment, ok := profile.ReviewerAssignment()
	if !ok || assignment.AgentTargetID != "codex" {
		t.Fatalf("ReviewerAssignment() = %#v, %v", assignment, ok)
	}
}

func TestSignatureIsOrderIndependent(t *testing.T) {
	left := Empty("w")
	left.Roles[RolePlanner] = Assignment{AgentTargetID: "codex"}
	left.Roles[RoleReviewer] = Assignment{AgentTargetID: "dsh", Model: "v4"}
	right := Empty("w")
	right.Roles[RoleReviewer] = Assignment{AgentTargetID: "dsh", Model: "v4"}
	right.Roles[RolePlanner] = Assignment{AgentTargetID: "codex"}
	if left.Signature() != right.Signature() {
		t.Fatalf("Signature() mismatch: %q vs %q", left.Signature(), right.Signature())
	}
}
