package api

import (
	"context"
	"strings"

	tuttigenerated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	"github.com/tutti-os/tutti/services/tuttid/apierrors"
)

type AgentSessionHandoffStore interface {
	ReserveAgentSessionHandoff(ctx context.Context, workspaceID, sourceID, targetID string) (string, error)
}

func (api DaemonAPI) ReserveAgentSessionHandoff(ctx context.Context, request tuttigenerated.ReserveAgentSessionHandoffRequestObject) (tuttigenerated.ReserveAgentSessionHandoffResponseObject, error) {
	if api.AgentSessionHandoffs == nil {
		return tuttigenerated.ReserveAgentSessionHandoff503JSONResponse{ServiceUnavailableErrorJSONResponse: serviceUnavailableError(apierrors.WorkspaceAgentSessionServiceUnavailable())}, nil
	}
	if request.Body == nil {
		return tuttigenerated.ReserveAgentSessionHandoff400JSONResponse{InvalidRequestErrorJSONResponse: invalidRequestError(apierrors.EmptyBody())}, nil
	}
	workspaceID := strings.TrimSpace(string(request.WorkspaceID))
	sourceID := strings.TrimSpace(string(request.AgentSessionID))
	targetID := strings.TrimSpace(request.Body.AgentTargetId)
	if workspaceID == "" || sourceID == "" || targetID == "" {
		return tuttigenerated.ReserveAgentSessionHandoff400JSONResponse{InvalidRequestErrorJSONResponse: invalidRequestError(apierrors.InvalidRequest("invalid_agent_handoff"))}, nil
	}
	id, err := api.AgentSessionHandoffs.ReserveAgentSessionHandoff(ctx, workspaceID, sourceID, targetID)
	if err != nil {
		return tuttigenerated.ReserveAgentSessionHandoff502JSONResponse{WorkspaceOperationErrorJSONResponse: workspaceOperationError(apierrors.WorkspaceOperationFailed(apierrors.WithCause(err)))}, nil
	}
	if id == "" {
		return tuttigenerated.ReserveAgentSessionHandoff404JSONResponse{WorkspaceNotFoundErrorJSONResponse: workspaceNotFoundError(apierrors.WorkspaceNotFound(apierrors.ReasonWorkspaceAgentSessionNotFound))}, nil
	}
	return tuttigenerated.ReserveAgentSessionHandoff200JSONResponse{AgentSessionId: id}, nil
}
