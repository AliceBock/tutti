package agenthost

import (
	"context"
	"fmt"

	storesqlite "github.com/tutti-os/tutti/packages/agent/store-sqlite"
)

func supportsSessionRewind(descriptor SessionForkDriverDescriptor) bool {
	return descriptor.ThroughTurn && descriptor.Kind == storesqlite.SessionRewindDriverACPMessageFork &&
		descriptor.StateBindingMode == SessionForkStateBindingProviderOwned
}

func committedSessionForkResult(commit storesqlite.SessionForkCommitResult) ForkSessionResult {
	result := ForkSessionResult{Operation: commit.Operation, Session: commit.Session}
	if !commit.Operation.InPlace() {
		result.Lineage = &commit.Lineage
	}
	return result
}

func (h *Host) commitAcceptedSessionFork(
	ctx context.Context, operation storesqlite.SessionForkOperation, now int64,
) (storesqlite.SessionForkCommitResult, error) {
	if !operation.InPlace() {
		return h.sessionForks.CommitSessionFork(ctx, operation.WorkspaceID, operation.OperationID, now)
	}

	ref := SessionRef{WorkspaceID: operation.WorkspaceID, AgentSessionID: operation.SourceAgentSessionID}
	release, err := h.acquireSession(ctx, ref)
	if err != nil {
		return storesqlite.SessionForkCommitResult{}, err
	}
	defer release()

	source, found, err := h.sessionForks.GetSessionForkSource(ctx, ref.WorkspaceID, ref.AgentSessionID)
	if err != nil {
		return storesqlite.SessionForkCommitResult{}, err
	}
	if !found || source.ProviderSessionID != operation.SourceProviderSessionID || source.ActiveTurnID != "" {
		// A concurrent attempt may already have committed under this lock.
		current, found, err := h.sessionForks.GetSessionForkOperation(ctx, operation.WorkspaceID, operation.OperationID)
		if err != nil {
			return storesqlite.SessionForkCommitResult{}, err
		}
		if found && current.Status == storesqlite.SessionForkStatusCommitted {
			return h.sessionForks.CommitSessionFork(ctx, operation.WorkspaceID, operation.OperationID, now)
		}
		return storesqlite.SessionForkCommitResult{}, fmt.Errorf("%w: source changed before rewind", storesqlite.ErrSessionForkMaterializationInconsistent)
	}
	if h.runtime != nil {
		if _, live := h.runtime.Session(ref.WorkspaceID, ref.AgentSessionID); live {
			if err := h.runtime.Close(ctx, RuntimeCloseInput{
				WorkspaceID: ref.WorkspaceID, AgentSessionID: ref.AgentSessionID, PreserveCanonicalState: true,
			}); err != nil {
				return storesqlite.SessionForkCommitResult{}, fmt.Errorf("stop prior provider session before rewind: %w", err)
			}
		}
	}
	return h.sessionForks.CommitSessionFork(ctx, operation.WorkspaceID, operation.OperationID, now)
}
