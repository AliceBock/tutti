package storesqlite

import (
	"context"
	"database/sql"
	"fmt"
)

// SessionRewindDriverACPMessageFork creates a verified provider-side copy of
// the requested prefix without modifying the original provider conversation.
const SessionRewindDriverACPMessageFork = "acp-message-fork"

func (op SessionForkOperation) InPlace() bool {
	return op.SourceAgentSessionID != "" && op.SourceAgentSessionID == op.TargetAgentSessionID
}

type sessionRewindCheckpoint struct {
	Revision         int64
	LastTurnSequence int64
}

func getSessionRewindCheckpoint(ctx context.Context, tx *sql.Tx, source Session, boundary int64) (sessionRewindCheckpoint, error) {
	if source.ActiveTurnID != "" {
		return sessionRewindCheckpoint{}, ErrSessionForkSourceState
	}
	var checkpoint sessionRewindCheckpoint
	var recoveryState string
	var hasActiveChild bool
	err := tx.QueryRowContext(ctx, `
SELECT history_revision, recovery_state,
       (SELECT COALESCE(MAX(sequence.turn_sequence), 0)
        FROM workspace_agent_turn_sequences sequence
        JOIN workspace_agent_turn_history turn_history
          ON turn_history.workspace_id = sequence.workspace_id
         AND turn_history.agent_session_id = sequence.agent_session_id
         AND turn_history.turn_id = sequence.turn_id
        WHERE sequence.workspace_id = history.workspace_id
          AND sequence.agent_session_id = history.agent_session_id
          AND turn_history.history_state = 'effective'),
       EXISTS(SELECT 1 FROM workspace_agent_sessions child
         WHERE child.workspace_id = history.workspace_id
           AND child.root_agent_session_id = history.agent_session_id
           AND child.deleted_at_unix_ms = 0
           AND child.active_turn_id <> '')
FROM workspace_agent_session_history history
WHERE workspace_id = ? AND agent_session_id = ?
`, source.WorkspaceID, source.ID).Scan(&checkpoint.Revision, &recoveryState, &checkpoint.LastTurnSequence, &hasActiveChild)
	if err != nil {
		return checkpoint, fmt.Errorf("read rewind checkpoint: %w", err)
	}
	if recoveryState != "ready" || hasActiveChild || checkpoint.LastTurnSequence <= boundary {
		return checkpoint, ErrSessionForkSourceState
	}
	return checkpoint, nil
}

// Keep the canonical Session and prefix Turn ids so handoffs, references,
// attachments and existing user metadata keep their identity.
func (s *Store) commitSessionRewindTx(
	ctx context.Context, tx *sql.Tx, op SessionForkOperation, snapshot sessionForkSnapshot, now int64,
) (SessionForkCommitResult, error) {
	source, found, err := getSessionForkSourceTx(ctx, tx, op.WorkspaceID, op.SourceAgentSessionID)
	if err != nil {
		return SessionForkCommitResult{}, err
	}
	if !found {
		return SessionForkCommitResult{}, ErrSessionForkMaterializationInconsistent
	}
	if op.Status == SessionForkStatusCommitted {
		return SessionForkCommitResult{Operation: op, Session: source}, nil
	}
	if op.Status != SessionForkStatusProviderAccepted || op.TargetProviderSessionID == "" {
		return SessionForkCommitResult{}, ErrSessionForkTransition
	}
	if snapshot.RewindHistory == nil || op.DriverKind != SessionRewindDriverACPMessageFork ||
		op.StateBindingMode != "provider_owned" || source.ProviderSessionID != op.SourceProviderSessionID ||
		source.MessageVersion != snapshot.Session.MessageVersion {
		return SessionForkCommitResult{}, fmt.Errorf("%w: source changed before rewind", ErrSessionForkMaterializationInconsistent)
	}
	boundary := snapshot.Turns[len(snapshot.Turns)-1].Sequence
	checkpoint, err := getSessionRewindCheckpoint(ctx, tx, source, boundary)
	if err == ErrSessionForkSourceState || (err == nil && checkpoint != *snapshot.RewindHistory) {
		return SessionForkCommitResult{}, fmt.Errorf("%w: effective history changed before rewind", ErrSessionForkMaterializationInconsistent)
	}
	if err != nil {
		return SessionForkCommitResult{}, err
	}
	bindings, err := sessionForkTargetProviderTurnBindings(snapshot, op)
	if err != nil {
		return SessionForkCommitResult{}, err
	}
	for _, item := range snapshot.Turns {
		binding, found := bindings[item.Turn.TurnID]
		if !found {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE workspace_agent_turns SET root_provider_turn_id = ?, provider_turn_binding_json = ?
WHERE workspace_id = ? AND agent_session_id = ? AND turn_id = ?
`, binding.ProviderTurnID, string(binding.ProviderTurnBindingJSON), op.WorkspaceID, source.ID, item.Turn.TurnID); err != nil {
			return SessionForkCommitResult{}, fmt.Errorf("bind retained rewind turn: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE workspace_agent_turn_history
SET history_state = 'retracted', retracted_by_operation_id = ?, updated_at_unix_ms = ?
WHERE workspace_id = ? AND agent_session_id = ? AND history_state = 'effective'
  AND turn_id IN (SELECT turn_id FROM workspace_agent_turn_sequences
    WHERE workspace_id = ? AND agent_session_id = ? AND turn_sequence > ?)
`, op.OperationID, now, op.WorkspaceID, source.ID, op.WorkspaceID, source.ID, boundary); err != nil {
		return SessionForkCommitResult{}, fmt.Errorf("retract later rewind turns: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE workspace_agent_session_history SET history_revision = history_revision + 1, updated_at_unix_ms = ?
WHERE workspace_id = ? AND agent_session_id = ?
`, now, op.WorkspaceID, source.ID); err != nil {
		return SessionForkCommitResult{}, fmt.Errorf("advance rewind history revision: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE workspace_agent_sessions
SET provider_session_id = ?, message_version = message_version + 1, updated_at_unix_ms = ?,
    internal_runtime_context_json = CASE WHEN title <> ''
      THEN json_set(internal_runtime_context_json, '$.tuttiInitialTitleEstablished', json('true'))
      ELSE internal_runtime_context_json END
WHERE workspace_id = ? AND agent_session_id = ?
`, op.TargetProviderSessionID, now, op.WorkspaceID, source.ID); err != nil {
		return SessionForkCommitResult{}, fmt.Errorf("replace rewind provider binding: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE workspace_agent_session_fork_operations
SET status = ?, target_turn_id = ?, completed_at_unix_ms = ?, updated_at_unix_ms = ?
WHERE workspace_id = ? AND operation_id = ? AND status = ?
`, SessionForkStatusCommitted, op.SourceTurnID, now, now, op.WorkspaceID, op.OperationID, SessionForkStatusProviderAccepted); err != nil {
		return SessionForkCommitResult{}, fmt.Errorf("complete in-place rewind: %w", err)
	}
	source, found, err = getSessionForkSourceTx(ctx, tx, op.WorkspaceID, op.SourceAgentSessionID)
	if err != nil {
		return SessionForkCommitResult{}, err
	}
	if !found {
		return SessionForkCommitResult{}, ErrSessionForkMaterializationInconsistent
	}
	mutations := []TransactionMutation{
		transactionMutation(op.WorkspaceID, source.ID, MutationEntitySession, source.ID, "history_replace", checkpoint.Revision+1),
		transactionMutation(op.WorkspaceID, source.ID, MutationEntitySessionForkOperation, op.OperationID, "complete", now),
	}
	delta, err := s.commitTransaction(ctx, tx, op.WorkspaceID, mutations)
	if err != nil {
		return SessionForkCommitResult{}, fmt.Errorf("commit in-place rewind: %w", err)
	}
	op.Status, op.TargetTurnID = SessionForkStatusCommitted, op.SourceTurnID
	op.CompletedAtUnixMS, op.UpdatedAtUnixMS = now, now
	op.CommitTransactionID, op.CommitDelta = delta.TransactionID, delta
	return SessionForkCommitResult{
		TransactionID: delta.TransactionID, CommitDelta: delta, Operation: op, Session: source, Changed: true,
	}, nil
}
