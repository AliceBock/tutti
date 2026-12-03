package tuttimodeorchestrator

import (
	"context"
	"errors"
	"testing"

	agenttargetbiz "github.com/tutti-os/tutti/services/tuttid/biz/agenttarget"
	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
)

type profileStoreStub struct {
	profile orchestratorprofilebiz.Profile
	found   bool
	puts    int
}

func (stub *profileStoreStub) GetOrchestratorRoleProfile(
	context.Context, string,
) (orchestratorprofilebiz.Profile, bool, error) {
	return stub.profile, stub.found, nil
}

func (stub *profileStoreStub) PutOrchestratorRoleProfile(
	_ context.Context,
	profile orchestratorprofilebiz.Profile,
) (orchestratorprofilebiz.Profile, error) {
	stub.profile = profile
	stub.found = true
	stub.puts++
	return profile, nil
}

type targetCatalogStub struct {
	targets []agenttargetbiz.Target
}

func (stub targetCatalogStub) List(context.Context) ([]agenttargetbiz.Target, error) {
	return stub.targets, nil
}

func TestServiceGetReturnsDefaultProfile(t *testing.T) {
	service := Service{Store: &profileStoreStub{}}
	profile, err := service.Get(context.Background(), " workspace-1 ")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if profile.WorkspaceID != "workspace-1" ||
		profile.ExecutionMode != orchestratorprofilebiz.ExecutionModeSingleAgent ||
		profile.MaxLoopRounds != orchestratorprofilebiz.DefaultMaxLoopRounds ||
		profile.GateMode != orchestratorprofilebiz.GateModeConfirmEachTransition {
		t.Fatalf("Get() profile = %#v", profile)
	}
}

func TestServicePutRejectsUnregisteredOrDisabledTargets(t *testing.T) {
	store := &profileStoreStub{}
	service := Service{
		Store: store,
		Targets: targetCatalogStub{targets: []agenttargetbiz.Target{
			{ID: "local:codex", Enabled: true},
			{ID: "local:dsh", Enabled: false},
		}},
	}
	update := Update{
		ExecutionMode: "single_agent",
		MaxLoopRounds: 2,
		GateMode:      "confirm_each_transition",
		Roles: map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment{
			orchestratorprofilebiz.RoleReviewer: {AgentTargetID: "local:missing"},
		},
	}
	if _, err := service.Put(context.Background(), "w", update); !errors.Is(err, ErrUnknownAgentTarget) {
		t.Fatalf("Put() error = %v, want ErrUnknownAgentTarget", err)
	}
	update.Roles[orchestratorprofilebiz.RoleReviewer] = orchestratorprofilebiz.Assignment{
		AgentTargetID: "local:dsh",
	}
	if _, err := service.Put(context.Background(), "w", update); !errors.Is(err, ErrDisabledAgentTarget) {
		t.Fatalf("Put() error = %v, want ErrDisabledAgentTarget", err)
	}
	if store.puts != 0 {
		t.Fatalf("invalid updates persisted %d times", store.puts)
	}
}

func TestServicePutPersistsAndResolvesReviewer(t *testing.T) {
	store := &profileStoreStub{}
	service := Service{
		Store: store,
		Targets: targetCatalogStub{targets: []agenttargetbiz.Target{
			{ID: "local:codex", Enabled: true},
		}},
	}
	profile, err := service.Put(context.Background(), "w", Update{
		ExecutionMode: "multi_agent",
		MaxLoopRounds: 3,
		GateMode:      "auto_until_decision_or_cap",
		Roles: map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment{
			orchestratorprofilebiz.RoleReviewer: {
				AgentTargetID: " local:codex ", Model: "gpt-5.1",
			},
		},
	})
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if profile.ExecutionMode != orchestratorprofilebiz.ExecutionModeMultiAgent ||
		profile.MaxLoopRounds != 3 ||
		profile.GateMode != orchestratorprofilebiz.GateModeAutoUntilDecisionOrCap {
		t.Fatalf("Put() profile = %#v", profile)
	}
	assignment, ok, err := service.ResolveReviewerAssignment(context.Background(), "w")
	if err != nil || !ok {
		t.Fatalf("ResolveReviewerAssignment() = %v, %v", ok, err)
	}
	if assignment.AgentTargetID != "local:codex" || assignment.Model != "gpt-5.1" {
		t.Fatalf("reviewer assignment = %#v", assignment)
	}
}

func TestServiceRejectsInvalidProfiles(t *testing.T) {
	service := Service{Store: &profileStoreStub{}}
	if _, err := service.Put(context.Background(), "w", Update{
		ExecutionMode: "parallel",
	}); !errors.Is(err, orchestratorprofilebiz.ErrInvalidProfile) {
		t.Fatalf("Put() error = %v, want ErrInvalidProfile", err)
	}
}

func TestValidateRoleTargetUsesCurrentCatalog(t *testing.T) {
	service := Service{Targets: targetCatalogStub{targets: []agenttargetbiz.Target{
		{ID: "enabled", Enabled: true},
		{ID: "disabled", Enabled: false},
	}}}
	for _, test := range []struct {
		id   string
		want error
	}{
		{" enabled ", nil},
		{"disabled", ErrDisabledAgentTarget},
		{"missing", ErrUnknownAgentTarget},
		{" ", ErrUnknownAgentTarget},
	} {
		if err := service.ValidateRoleTarget(context.Background(), test.id); !errors.Is(err, test.want) {
			t.Errorf("target %q: got %v, want %v", test.id, err, test.want)
		}
	}
}
