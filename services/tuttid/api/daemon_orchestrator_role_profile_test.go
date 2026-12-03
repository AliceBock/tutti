package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	tuttigenerated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
	tuttiorchestratorservice "github.com/tutti-os/tutti/services/tuttid/service/tuttiorchestrator"
)

type stubOrchestratorRoleProfileService struct {
	profile orchestratorprofilebiz.Profile
	update  tuttiorchestratorservice.Update
	getErr  error
	putErr  error
}

func (stub *stubOrchestratorRoleProfileService) Get(
	context.Context, string,
) (orchestratorprofilebiz.Profile, error) {
	return stub.profile, stub.getErr
}

func (stub *stubOrchestratorRoleProfileService) Put(
	_ context.Context,
	_ string,
	update tuttiorchestratorservice.Update,
) (orchestratorprofilebiz.Profile, error) {
	stub.update = update
	return stub.profile, stub.putErr
}

func TestGetWorkspaceOrchestratorRoleProfileReturnsDefaults(t *testing.T) {
	api := DaemonAPI{OrchestratorRoleProfileService: &stubOrchestratorRoleProfileService{
		profile: orchestratorprofilebiz.Empty("ws-1"),
	}}
	response, err := api.GetWorkspaceOrchestratorRoleProfile(
		context.Background(),
		tuttigenerated.GetWorkspaceOrchestratorRoleProfileRequestObject{
			WorkspaceID: "ws-1",
		},
	)
	if err != nil {
		t.Fatalf("GetWorkspaceOrchestratorRoleProfile() error = %v", err)
	}
	ok, isType := response.(tuttigenerated.GetWorkspaceOrchestratorRoleProfile200JSONResponse)
	if !isType {
		t.Fatalf("response = %T, want 200", response)
	}
	profile := tuttigenerated.OrchestratorRoleProfile(ok)
	if profile.WorkspaceId != "ws-1" ||
		profile.ExecutionMode != tuttigenerated.OrchestratorRoleProfileExecutionModeSingleAgent ||
		profile.MaxLoopRounds != orchestratorprofilebiz.DefaultMaxLoopRounds ||
		profile.GateMode != tuttigenerated.OrchestratorRoleProfileGateModeConfirmEachTransition {
		t.Fatalf("profile = %#v", profile)
	}
}

func TestPutWorkspaceOrchestratorRoleProfileMapsBindings(t *testing.T) {
	stub := &stubOrchestratorRoleProfileService{
		profile: orchestratorprofilebiz.Profile{
			WorkspaceID:   "ws-1",
			ExecutionMode: orchestratorprofilebiz.ExecutionModeMultiAgent,
			MaxLoopRounds: 3,
			GateMode:      orchestratorprofilebiz.GateModeAutoUntilDecisionOrCap,
			Roles: map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment{
				orchestratorprofilebiz.RoleReviewer: {
					AgentTargetID: "local:codex", Model: "gpt-5.1",
				},
			},
		},
	}
	api := DaemonAPI{OrchestratorRoleProfileService: stub}
	response, err := api.PutWorkspaceOrchestratorRoleProfile(
		context.Background(),
		tuttigenerated.PutWorkspaceOrchestratorRoleProfileRequestObject{
			WorkspaceID: "ws-1",
			Body: &tuttigenerated.OrchestratorRoleProfileUpdate{
				ExecutionMode: tuttigenerated.OrchestratorRoleProfileUpdateExecutionModeMultiAgent,
				MaxLoopRounds: 3,
				GateMode:      tuttigenerated.OrchestratorRoleProfileUpdateGateModeAutoUntilDecisionOrCap,
				Roles: &tuttigenerated.OrchestratorRoleBindings{
					Reviewer: &tuttigenerated.OrchestratorRoleAssignment{
						AgentTargetId: stringPointer("local:codex"),
						Model:         stringPointer("gpt-5.1"),
					},
				},
			},
		},
	)
	if err != nil {
		t.Fatalf("PutWorkspaceOrchestratorRoleProfile() error = %v", err)
	}
	if stub.update.ExecutionMode != "multi_agent" ||
		stub.update.MaxLoopRounds != 3 ||
		stub.update.GateMode != "auto_until_decision_or_cap" {
		t.Fatalf("service update = %#v", stub.update)
	}
	reviewer, ok := stub.update.Roles[orchestratorprofilebiz.RoleReviewer]
	if !ok || reviewer.AgentTargetID != "local:codex" || reviewer.Model != "gpt-5.1" {
		t.Fatalf("reviewer assignment = %#v, %v", reviewer, ok)
	}
	body, isType := response.(tuttigenerated.PutWorkspaceOrchestratorRoleProfile200JSONResponse)
	if !isType {
		t.Fatalf("response = %T, want 200", response)
	}
	if body.Roles.Reviewer == nil ||
		body.Roles.Reviewer.AgentTargetId == nil ||
		*body.Roles.Reviewer.AgentTargetId != "local:codex" {
		t.Fatalf("response reviewer = %#v", body.Roles.Reviewer)
	}
}

func TestPutWorkspaceOrchestratorRoleProfileRejectsInvalidProfiles(t *testing.T) {
	api := DaemonAPI{OrchestratorRoleProfileService: &stubOrchestratorRoleProfileService{
		putErr: orchestratorprofilebiz.ErrInvalidProfile,
	}}
	response, err := api.PutWorkspaceOrchestratorRoleProfile(
		context.Background(),
		tuttigenerated.PutWorkspaceOrchestratorRoleProfileRequestObject{
			WorkspaceID: "ws-1",
			Body: &tuttigenerated.OrchestratorRoleProfileUpdate{
				ExecutionMode: tuttigenerated.OrchestratorRoleProfileUpdateExecutionModeSingleAgent,
				MaxLoopRounds: 2,
				GateMode:      tuttigenerated.OrchestratorRoleProfileUpdateGateModeConfirmEachTransition,
			},
		},
	)
	if err != nil {
		t.Fatalf("PutWorkspaceOrchestratorRoleProfile() error = %v", err)
	}
	rejected, ok := response.(tuttigenerated.PutWorkspaceOrchestratorRoleProfile400JSONResponse)
	if !ok {
		t.Fatalf("response = %T, want 400", response)
	}
	recorder := httptest.NewRecorder()
	if err := rejected.VisitPutWorkspaceOrchestratorRoleProfileResponse(recorder); err != nil {
		t.Fatalf("visit error = %v", err)
	}
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("http status = %d, want 400", recorder.Code)
	}
	var body tuttigenerated.ApiErrorResponse
	decodeGeneratedRouteResponse(t, recorder, &body)
	if body.Error.Code != tuttigenerated.InvalidRequest ||
		body.Error.Reason == nil ||
		*body.Error.Reason != "invalid_orchestrator_role_profile" {
		t.Fatalf("error = %#v", body.Error)
	}
}

func TestPutWorkspaceOrchestratorRoleProfileRejectsUnknownTargets(t *testing.T) {
	api := DaemonAPI{OrchestratorRoleProfileService: &stubOrchestratorRoleProfileService{
		putErr: tuttiorchestratorservice.ErrUnknownAgentTarget,
	}}
	response, err := api.PutWorkspaceOrchestratorRoleProfile(
		context.Background(),
		tuttigenerated.PutWorkspaceOrchestratorRoleProfileRequestObject{
			WorkspaceID: "ws-1",
			Body: &tuttigenerated.OrchestratorRoleProfileUpdate{
				ExecutionMode: tuttigenerated.OrchestratorRoleProfileUpdateExecutionModeSingleAgent,
				MaxLoopRounds: 2,
				GateMode:      tuttigenerated.OrchestratorRoleProfileUpdateGateModeConfirmEachTransition,
			},
		},
	)
	if err != nil {
		t.Fatalf("PutWorkspaceOrchestratorRoleProfile() error = %v", err)
	}
	if _, ok := response.(tuttigenerated.PutWorkspaceOrchestratorRoleProfile400JSONResponse); !ok {
		t.Fatalf("response = %T, want 400", response)
	}
}

func TestOpenAPIDefinesOrchestratorRoleProfileContract(t *testing.T) {
	raw, err := os.ReadFile("openapi/tuttid.v1.yaml")
	if err != nil {
		t.Fatalf("ReadFile(openapi) error = %v", err)
	}
	document := string(raw)
	for _, required := range []string{
		"/v1/workspaces/{workspaceID}/orchestrator-role-profile:",
		"operationId: getWorkspaceOrchestratorRoleProfile",
		"operationId: putWorkspaceOrchestratorRoleProfile",
		"OrchestratorRoleProfileUpdate:",
		"auto_until_decision_or_cap",
		"repair_planner",
		"architecture_advisor",
	} {
		if !strings.Contains(document, required) {
			t.Fatalf("OpenAPI is missing Orchestrator role profile contract %q", required)
		}
	}
}
