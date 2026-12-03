package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	tuttigenerated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	"github.com/tutti-os/tutti/services/tuttid/apierrors"
	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
	tuttiorchestratorservice "github.com/tutti-os/tutti/services/tuttid/service/tuttiorchestrator"
	tuttitypes "github.com/tutti-os/tutti/services/tuttid/types"
)

// OrchestratorRoleProfileService owns the workspace-level Orchestrator role
// assignment table.
type OrchestratorRoleProfileService interface {
	Get(context.Context, string) (orchestratorprofilebiz.Profile, error)
	Put(context.Context, string, tuttiorchestratorservice.Update) (orchestratorprofilebiz.Profile, error)
}

func registerOrchestratorRoleProfileRoutes(
	mux *http.ServeMux,
	wrapper *tuttigenerated.ServerInterfaceWrapper,
) {
	mux.HandleFunc("/v1/workspaces/{workspaceID}/orchestrator-role-profile", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			wrapper.GetWorkspaceOrchestratorRoleProfile(w, r)
		case http.MethodPut:
			wrapper.PutWorkspaceOrchestratorRoleProfile(w, r)
		default:
			tuttitypes.WriteMethodNotAllowed(w)
		}
	})
}

func (api DaemonAPI) GetWorkspaceOrchestratorRoleProfile(
	ctx context.Context,
	request tuttigenerated.GetWorkspaceOrchestratorRoleProfileRequestObject,
) (tuttigenerated.GetWorkspaceOrchestratorRoleProfileResponseObject, error) {
	if api.OrchestratorRoleProfileService == nil {
		return tuttigenerated.GetWorkspaceOrchestratorRoleProfile503JSONResponse{
			ServiceUnavailableErrorJSONResponse: serviceUnavailableError(
				apierrors.ServiceUnavailable(
					"orchestrator_role_profile_service_unavailable",
					apierrors.WithDeveloperMessage("orchestrator role profile service is unavailable"),
				),
			),
		}, nil
	}
	profile, err := api.OrchestratorRoleProfileService.Get(ctx, request.WorkspaceID)
	if err != nil {
		return writeGetOrchestratorRoleProfileError(err), nil
	}
	return tuttigenerated.GetWorkspaceOrchestratorRoleProfile200JSONResponse(
		generatedOrchestratorRoleProfile(profile),
	), nil
}

func (api DaemonAPI) PutWorkspaceOrchestratorRoleProfile(
	ctx context.Context,
	request tuttigenerated.PutWorkspaceOrchestratorRoleProfileRequestObject,
) (tuttigenerated.PutWorkspaceOrchestratorRoleProfileResponseObject, error) {
	if api.OrchestratorRoleProfileService == nil {
		return tuttigenerated.PutWorkspaceOrchestratorRoleProfile503JSONResponse{
			ServiceUnavailableErrorJSONResponse: serviceUnavailableError(
				apierrors.ServiceUnavailable(
					"orchestrator_role_profile_service_unavailable",
					apierrors.WithDeveloperMessage("orchestrator role profile service is unavailable"),
				),
			),
		}, nil
	}
	if request.Body == nil {
		return tuttigenerated.PutWorkspaceOrchestratorRoleProfile400JSONResponse{
			InvalidRequestErrorJSONResponse: invalidRequestError(
				apierrors.InvalidRequest(
					"invalid_orchestrator_role_profile",
					apierrors.WithDeveloperMessage("request body is required"),
				),
			),
		}, nil
	}
	profile, err := api.OrchestratorRoleProfileService.Put(
		ctx,
		request.WorkspaceID,
		orchestratorUpdateFromGenerated(*request.Body),
	)
	if err != nil {
		return writePutOrchestratorRoleProfileError(err), nil
	}
	return tuttigenerated.PutWorkspaceOrchestratorRoleProfile200JSONResponse(
		generatedOrchestratorRoleProfile(profile),
	), nil
}

func orchestratorUpdateFromGenerated(
	body tuttigenerated.OrchestratorRoleProfileUpdate,
) tuttiorchestratorservice.Update {
	return tuttiorchestratorservice.Update{
		ExecutionMode: string(body.ExecutionMode),
		MaxLoopRounds: body.MaxLoopRounds,
		GateMode:      string(body.GateMode),
		Roles:         orchestratorRolesFromGenerated(body.Roles),
	}
}

func orchestratorRolesFromGenerated(
	bindings *tuttigenerated.OrchestratorRoleBindings,
) map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment {
	roles := map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment{}
	if bindings == nil {
		return roles
	}
	assign := func(role orchestratorprofilebiz.Role, assignment *tuttigenerated.OrchestratorRoleAssignment) {
		if assignment == nil {
			return
		}
		roles[role] = orchestratorprofilebiz.Assignment{
			AgentTargetID:    orchestratorTrimmedString(assignment.AgentTargetId),
			Model:            orchestratorTrimmedString(assignment.Model),
			ReasoningEffort:  orchestratorTrimmedString(assignment.ReasoningEffort),
			PermissionModeID: orchestratorTrimmedString(assignment.PermissionModeId),
		}
	}
	assign(orchestratorprofilebiz.RolePlanner, bindings.Planner)
	assign(orchestratorprofilebiz.RoleExecutor, bindings.Executor)
	assign(orchestratorprofilebiz.RoleReviewer, bindings.Reviewer)
	assign(orchestratorprofilebiz.RoleRepairPlanner, bindings.RepairPlanner)
	assign(orchestratorprofilebiz.RoleArchitectureAdvisor, bindings.ArchitectureAdvisor)
	return roles
}

func generatedOrchestratorRoleProfile(
	profile orchestratorprofilebiz.Profile,
) tuttigenerated.OrchestratorRoleProfile {
	return tuttigenerated.OrchestratorRoleProfile{
		WorkspaceId:   profile.WorkspaceID,
		ExecutionMode: tuttigenerated.OrchestratorRoleProfileExecutionMode(profile.ExecutionMode),
		MaxLoopRounds: profile.EffectiveMaxLoopRounds(),
		GateMode:      generatedGateMode(profile.GateMode),
		Roles:         generatedOrchestratorRoleBindings(profile.Roles),
	}
}

func generatedOrchestratorRoleBindings(
	roles map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment,
) tuttigenerated.OrchestratorRoleBindings {
	bindings := tuttigenerated.OrchestratorRoleBindings{}
	assignment := func(role orchestratorprofilebiz.Role) *tuttigenerated.OrchestratorRoleAssignment {
		value, ok := roles[role]
		if !ok || (!value.Assigned() && value.Model == "" && value.ReasoningEffort == "" && value.PermissionModeID == "") {
			return nil
		}
		return &tuttigenerated.OrchestratorRoleAssignment{
			AgentTargetId:    orchestratorOptionalString(value.AgentTargetID),
			Model:            orchestratorOptionalString(value.Model),
			ReasoningEffort:  orchestratorOptionalString(value.ReasoningEffort),
			PermissionModeId: orchestratorOptionalString(value.PermissionModeID),
		}
	}
	bindings.Planner = assignment(orchestratorprofilebiz.RolePlanner)
	bindings.Executor = assignment(orchestratorprofilebiz.RoleExecutor)
	bindings.Reviewer = assignment(orchestratorprofilebiz.RoleReviewer)
	bindings.RepairPlanner = assignment(orchestratorprofilebiz.RoleRepairPlanner)
	bindings.ArchitectureAdvisor = assignment(orchestratorprofilebiz.RoleArchitectureAdvisor)
	return bindings
}

func generatedGateMode(mode orchestratorprofilebiz.GateMode) tuttigenerated.OrchestratorRoleProfileGateMode {
	if mode == orchestratorprofilebiz.GateModeAutoUntilDecisionOrCap {
		return tuttigenerated.OrchestratorRoleProfileGateModeAutoUntilDecisionOrCap
	}
	return tuttigenerated.OrchestratorRoleProfileGateModeConfirmEachTransition
}

func writeGetOrchestratorRoleProfileError(err error) tuttigenerated.GetWorkspaceOrchestratorRoleProfileResponseObject {
	switch {
	case errors.Is(err, tuttiorchestratorservice.ErrServiceUnavailable):
		return tuttigenerated.GetWorkspaceOrchestratorRoleProfile503JSONResponse{
			ServiceUnavailableErrorJSONResponse: serviceUnavailableError(
				apierrors.ServiceUnavailable(
					"orchestrator_role_profile_service_unavailable",
					apierrors.WithDeveloperMessage(err.Error()),
				),
			),
		}
	default:
		return tuttigenerated.GetWorkspaceOrchestratorRoleProfile502JSONResponse{
			WorkspaceOperationErrorJSONResponse: workspaceOperationError(
				apierrors.WorkspaceOperationFailed(apierrors.WithCause(err)),
			),
		}
	}
}

func writePutOrchestratorRoleProfileError(err error) tuttigenerated.PutWorkspaceOrchestratorRoleProfileResponseObject {
	switch {
	case errors.Is(err, orchestratorprofilebiz.ErrInvalidProfile),
		errors.Is(err, tuttiorchestratorservice.ErrUnknownAgentTarget),
		errors.Is(err, tuttiorchestratorservice.ErrDisabledAgentTarget):
		return tuttigenerated.PutWorkspaceOrchestratorRoleProfile400JSONResponse{
			InvalidRequestErrorJSONResponse: invalidRequestError(
				apierrors.InvalidRequest(
					"invalid_orchestrator_role_profile",
					apierrors.WithDeveloperMessage(err.Error()),
				),
			),
		}
	case errors.Is(err, tuttiorchestratorservice.ErrServiceUnavailable):
		return tuttigenerated.PutWorkspaceOrchestratorRoleProfile503JSONResponse{
			ServiceUnavailableErrorJSONResponse: serviceUnavailableError(
				apierrors.ServiceUnavailable(
					"orchestrator_role_profile_service_unavailable",
					apierrors.WithDeveloperMessage(err.Error()),
				),
			),
		}
	default:
		return tuttigenerated.PutWorkspaceOrchestratorRoleProfile502JSONResponse{
			WorkspaceOperationErrorJSONResponse: workspaceOperationError(
				apierrors.WorkspaceOperationFailed(apierrors.WithCause(err)),
			),
		}
	}
}

func orchestratorTrimmedString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func orchestratorOptionalString(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return stringPointer(value)
}
