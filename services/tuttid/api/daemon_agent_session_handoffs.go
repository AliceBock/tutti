package api

import (
	"context"
	"strings"

	tuttigenerated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	"github.com/tutti-os/tutti/services/tuttid/apierrors"
	workspacebiz "github.com/tutti-os/tutti/services/tuttid/biz/workspace"
)

type AgentSessionHandoffStore interface {
	ReserveAgentSessionHandoff(ctx context.Context, workspaceID, sourceID, targetID string) (string, error)
	ReserveNewAgentSessionHandoff(ctx context.Context, workspaceID, sourceID, targetID, requestID string) (string, error)
	ListAgentSessionHandoffDestinations(ctx context.Context, workspaceID, sourceID string, includeSource bool) ([]workspacebiz.AgentHandoffDestination, error)
}

func (api DaemonAPI) ListAgentSessionHandoffDestinations(ctx context.Context, request tuttigenerated.ListAgentSessionHandoffDestinationsRequestObject) (tuttigenerated.ListAgentSessionHandoffDestinationsResponseObject, error) {
	if api.AgentSessionHandoffs == nil {
		return tuttigenerated.ListAgentSessionHandoffDestinations503JSONResponse{ServiceUnavailableErrorJSONResponse: serviceUnavailableError(apierrors.WorkspaceAgentSessionServiceUnavailable())}, nil
	}
	members, err := api.AgentSessionHandoffs.ListAgentSessionHandoffDestinations(ctx, string(request.WorkspaceID), string(request.AgentSessionID), request.Params.IncludeSource != nil && *request.Params.IncludeSource)
	if err != nil {
		return tuttigenerated.ListAgentSessionHandoffDestinations502JSONResponse{WorkspaceOperationErrorJSONResponse: workspaceOperationError(apierrors.WorkspaceOperationFailed(apierrors.WithCause(err)))}, nil
	}
	response := make(tuttigenerated.ListAgentSessionHandoffDestinations200JSONResponse, 0, len(members))
	for _, member := range members {
		var source *string
		if member.SourceSessionID != "" {
			source = &member.SourceSessionID
		}
		response = append(response, tuttigenerated.AgentHandoffDestination{
			SourceSessionId: source,
			AgentSessionId:  member.SessionID, AgentTargetId: member.TargetID, Title: member.Title, Ordinal: member.Ordinal,
		})
	}
	return response, nil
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
	existing, create := request.Body.DestinationSessionId, request.Body.CreateRequestId
	if workspaceID == "" || sourceID == "" || targetID == "" ||
		(existing != nil && (strings.TrimSpace(*existing) == "" || create != nil)) ||
		(create != nil && (strings.TrimSpace(*create) == "" || len(*create) > 128)) {
		return tuttigenerated.ReserveAgentSessionHandoff400JSONResponse{InvalidRequestErrorJSONResponse: invalidRequestError(apierrors.InvalidRequest("invalid_agent_handoff"))}, nil
	}
	var id string
	var err error
	switch {
	case existing != nil:
		var members []workspacebiz.AgentHandoffDestination
		members, err = api.AgentSessionHandoffs.ListAgentSessionHandoffDestinations(ctx, workspaceID, sourceID, false)
		for _, member := range members {
			if member.SessionID == strings.TrimSpace(*existing) && member.TargetID == targetID {
				id = member.SessionID
				break
			}
		}
	case create != nil:
		id, err = api.AgentSessionHandoffs.ReserveNewAgentSessionHandoff(ctx, workspaceID, sourceID, targetID, strings.TrimSpace(*create))
	default:
		id, err = api.AgentSessionHandoffs.ReserveAgentSessionHandoff(ctx, workspaceID, sourceID, targetID)
	}
	if err != nil {
		return tuttigenerated.ReserveAgentSessionHandoff502JSONResponse{WorkspaceOperationErrorJSONResponse: workspaceOperationError(apierrors.WorkspaceOperationFailed(apierrors.WithCause(err)))}, nil
	}
	if id == "" {
		return tuttigenerated.ReserveAgentSessionHandoff404JSONResponse{WorkspaceNotFoundErrorJSONResponse: workspaceNotFoundError(apierrors.WorkspaceNotFound(apierrors.ReasonWorkspaceAgentSessionNotFound))}, nil
	}
	return tuttigenerated.ReserveAgentSessionHandoff200JSONResponse{AgentSessionId: id}, nil
}
