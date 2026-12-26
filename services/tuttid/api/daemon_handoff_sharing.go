package api

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	tuttigenerated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	"github.com/tutti-os/tutti/services/tuttid/apierrors"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

func handoffSharedAPICommit(commit handoffsharing.Commit) tuttigenerated.HandoffCommit {
	return tuttigenerated.HandoffCommit{FileChanges: &commit.FileChanges, Repository: commit.Repository, Branch: commit.Branch, Sha: commit.SHA}
}

func handoffSharedAPISnapshot(snapshot handoffsharing.Snapshot) tuttigenerated.HandoffSharedSnapshot {
	var response tuttigenerated.HandoffSharedSnapshot
	if snapshot.ID != "" {
		response.SharedId = &snapshot.ID
	}
	if snapshot.Materials != nil {
		preview := snapshot.MaterialText()
		response.MaterialsRevision = &snapshot.Materials.Revision
		response.MaterialPreview = &preview
	}
	if snapshot.Delivered {
		response.Delivered = &snapshot.Delivered
	}
	if record := snapshot.Commit; record != nil {
		response.Commit = &tuttigenerated.HandoffSharedCommitRecord{
			Commit: handoffSharedAPICommit(record.Commit), Note: record.Note,
			SourceSessionId: record.SourceSessionID, UpdatedAtUnixMs: record.UpdatedAtUnixMS, Revision: record.Revision,
		}
	}
	return response
}

func (api DaemonAPI) GetHandoffShared(ctx context.Context, request tuttigenerated.GetHandoffSharedRequestObject) (tuttigenerated.GetHandoffSharedResponseObject, error) {
	if api.AgentHandoffSharing.Store == nil {
		return tuttigenerated.GetHandoffShared503JSONResponse{ServiceUnavailableErrorJSONResponse: serviceUnavailableError(apierrors.WorkspaceAgentSessionServiceUnavailable())}, nil
	}
	workspaceID := strings.TrimSpace(string(request.WorkspaceID))
	sessionID := strings.TrimSpace(string(request.AgentSessionID))
	var value handoffsharing.Snapshot
	var err error
	if targetID := strings.TrimSpace(stringPtrValue(request.Params.TargetSessionId)); targetID != "" {
		value, err = api.AgentHandoffSharing.ReadContext(ctx, workspaceID, sessionID, targetID)
	} else {
		value, err = api.AgentHandoffSharing.Read(ctx, workspaceID, sessionID)
	}
	switch {
	case err == nil:
		return tuttigenerated.GetHandoffShared200JSONResponse(handoffSharedAPISnapshot(value)), nil
	case errors.Is(err, handoffsharing.ErrGroupNotFound):
		return tuttigenerated.GetHandoffShared404JSONResponse{WorkspaceNotFoundErrorJSONResponse: workspaceNotFoundError(apierrors.WorkspaceNotFound("handoff_group_not_found"))}, nil
	case errors.Is(err, handoffsharing.ErrConflict):
		return tuttigenerated.GetHandoffShared409JSONResponse{WorkspaceOperationErrorJSONResponse: workspaceOperationError(apierrors.New(apierrors.StatusConflict, tuttigenerated.WorkspaceOperationFailed, "handoff_shared_conflict"))}, nil
	case errors.Is(err, handoffsharing.ErrCommitUnavailable):
		return tuttigenerated.GetHandoffShared400JSONResponse{InvalidRequestErrorJSONResponse: invalidRequestError(apierrors.InvalidRequest("handoff_commit_unavailable"))}, nil
	default:
		return tuttigenerated.GetHandoffShared502JSONResponse(workspaceOperationError(apierrors.WorkspaceOperationFailed(apierrors.WithCause(err)))), nil
	}
}

func (api DaemonAPI) PreviewHandoffSharedCommit(ctx context.Context, request tuttigenerated.PreviewHandoffSharedCommitRequestObject) (tuttigenerated.PreviewHandoffSharedCommitResponseObject, error) {
	if api.AgentHandoffSharing.Store == nil {
		return tuttigenerated.PreviewHandoffSharedCommit503JSONResponse{ServiceUnavailableErrorJSONResponse: serviceUnavailableError(apierrors.WorkspaceAgentSessionServiceUnavailable())}, nil
	}
	workspaceID := strings.TrimSpace(string(request.WorkspaceID))
	sessionID := strings.TrimSpace(string(request.AgentSessionID))
	value, err := api.AgentHandoffSharing.PreviewCommit(ctx, workspaceID, sessionID)
	switch {
	case err == nil:
		return tuttigenerated.PreviewHandoffSharedCommit200JSONResponse(handoffSharedAPICommit(value)), nil
	case errors.Is(err, handoffsharing.ErrGroupNotFound):
		return tuttigenerated.PreviewHandoffSharedCommit404JSONResponse{WorkspaceNotFoundErrorJSONResponse: workspaceNotFoundError(apierrors.WorkspaceNotFound("handoff_group_not_found"))}, nil
	case errors.Is(err, handoffsharing.ErrConflict):
		return tuttigenerated.PreviewHandoffSharedCommit409JSONResponse{WorkspaceOperationErrorJSONResponse: workspaceOperationError(apierrors.New(apierrors.StatusConflict, tuttigenerated.WorkspaceOperationFailed, "handoff_shared_conflict"))}, nil
	case errors.Is(err, handoffsharing.ErrCommitUnavailable):
		return tuttigenerated.PreviewHandoffSharedCommit400JSONResponse{InvalidRequestErrorJSONResponse: invalidRequestError(apierrors.InvalidRequest("handoff_commit_unavailable"))}, nil
	default:
		return tuttigenerated.PreviewHandoffSharedCommit502JSONResponse(workspaceOperationError(apierrors.WorkspaceOperationFailed(apierrors.WithCause(err)))), nil
	}
}

func (api DaemonAPI) RecordHandoffSharedCommit(ctx context.Context, request tuttigenerated.RecordHandoffSharedCommitRequestObject) (tuttigenerated.RecordHandoffSharedCommitResponseObject, error) {
	if api.AgentHandoffSharing.Store == nil {
		return tuttigenerated.RecordHandoffSharedCommit503JSONResponse{ServiceUnavailableErrorJSONResponse: serviceUnavailableError(apierrors.WorkspaceAgentSessionServiceUnavailable())}, nil
	}
	workspaceID := strings.TrimSpace(string(request.WorkspaceID))
	sessionID := strings.TrimSpace(string(request.AgentSessionID))
	if request.Body == nil || request.Body.ExpectedRevision < 0 {
		return tuttigenerated.RecordHandoffSharedCommit400JSONResponse{InvalidRequestErrorJSONResponse: invalidRequestError(apierrors.InvalidRequest("invalid_handoff_commit"))}, nil
	}
	var note string
	if request.Body.Note != nil {
		note = strings.TrimSpace(*request.Body.Note)
	}
	if utf8.RuneCountInString(note) > 512 {
		return tuttigenerated.RecordHandoffSharedCommit400JSONResponse{InvalidRequestErrorJSONResponse: invalidRequestError(apierrors.InvalidRequest("invalid_handoff_commit_note"))}, nil
	}
	commit := request.Body.Commit
	value, err := api.AgentHandoffSharing.RecordCommit(ctx, workspaceID, sessionID,
		handoffsharing.Commit{FileChanges: stringPtrValue(commit.FileChanges), Repository: commit.Repository, Branch: commit.Branch, SHA: commit.Sha}, note, request.Body.ExpectedRevision)
	switch {
	case err == nil:
		return tuttigenerated.RecordHandoffSharedCommit200JSONResponse(handoffSharedAPISnapshot(value)), nil
	case errors.Is(err, handoffsharing.ErrGroupNotFound):
		return tuttigenerated.RecordHandoffSharedCommit404JSONResponse{WorkspaceNotFoundErrorJSONResponse: workspaceNotFoundError(apierrors.WorkspaceNotFound("handoff_group_not_found"))}, nil
	case errors.Is(err, handoffsharing.ErrConflict):
		return tuttigenerated.RecordHandoffSharedCommit409JSONResponse{WorkspaceOperationErrorJSONResponse: workspaceOperationError(apierrors.New(apierrors.StatusConflict, tuttigenerated.WorkspaceOperationFailed, "handoff_shared_conflict"))}, nil
	case errors.Is(err, handoffsharing.ErrCommitUnavailable):
		return tuttigenerated.RecordHandoffSharedCommit400JSONResponse{InvalidRequestErrorJSONResponse: invalidRequestError(apierrors.InvalidRequest("handoff_commit_unavailable"))}, nil
	default:
		return tuttigenerated.RecordHandoffSharedCommit502JSONResponse(workspaceOperationError(apierrors.WorkspaceOperationFailed(apierrors.WithCause(err)))), nil
	}
}
