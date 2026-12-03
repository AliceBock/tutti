package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
)

// AdmitTuttiModeRoleDispatch prepares one delegated role session idempotently.
func (s *SQLiteStore) AdmitTuttiModeRoleDispatch(
	ctx context.Context,
	admission executionbiz.RoleDispatchAdmission,
) (executionbiz.RoleDispatch, error) {
	if strings.TrimSpace(admission.DispatchID) == "" {
		admission.DispatchID = executionbiz.RoleDispatchID(
			admission.ExecutionID, admission.Round, admission.Role, admission.ClientSubmitID,
		)
	}
	if _, err := s.writeDB.ExecContext(ctx, `
INSERT OR IGNORE INTO workspace_tutti_role_dispatches (
  workspace_id, dispatch_id, execution_id, issue_id, checkpoint_id,
  graph_revision, loop_round, role, decision, architecture_session_id,
  agent_target_id, model, reasoning_effort, session_id, client_submit_id,
  status, created_at_unix_ms, updated_at_unix_ms
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'prepared', ?, ?)
`, admission.WorkspaceID, admission.DispatchID, admission.ExecutionID,
		admission.IssueID, admission.CheckpointID, admission.GraphRevision,
		admission.Round, admission.Role, string(admission.Decision),
		admission.ArchitectureSessionID, admission.AgentTargetID,
		admission.Model, admission.ReasoningEffort, admission.SessionID,
		admission.ClientSubmitID, unixMs(admission.Now), unixMs(admission.Now)); err != nil {
		return executionbiz.RoleDispatch{}, fmt.Errorf("admit role dispatch: %w", err)
	}
	return s.getTuttiModeRoleDispatch(ctx, admission.WorkspaceID, admission.DispatchID)
}

// MarkTuttiModeRoleDispatchDispatched records the canonical delegated turn.
func (s *SQLiteStore) MarkTuttiModeRoleDispatchDispatched(
	ctx context.Context,
	workspaceID string,
	dispatchID string,
	sessionID string,
	turnID string,
	now time.Time,
) error {
	result, err := s.writeDB.ExecContext(ctx, `
UPDATE workspace_tutti_role_dispatches
SET status = 'dispatched', turn_id = ?, updated_at_unix_ms = ?
WHERE workspace_id = ? AND dispatch_id = ? AND status = 'prepared'
`, turnID, unixMs(now), workspaceID, dispatchID)
	if err != nil {
		return fmt.Errorf("mark role dispatch dispatched: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 1 {
		return nil
	}
	dispatch, err := s.getTuttiModeRoleDispatch(ctx, workspaceID, dispatchID)
	if err != nil {
		return err
	}
	if dispatch.SessionID != sessionID || dispatch.TurnID != turnID {
		return executionbiz.ErrRoleDispatchRejected
	}
	return nil
}

// MarkTuttiModeRoleDispatchSettled finalizes one delegated turn.
func (s *SQLiteStore) MarkTuttiModeRoleDispatchSettled(
	ctx context.Context,
	workspaceID string,
	sessionID string,
	turnID string,
	now time.Time,
) (executionbiz.RoleDispatch, bool, error) {
	dispatch, err := s.getTuttiModeRoleDispatchByTurn(ctx, workspaceID, sessionID, turnID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return executionbiz.RoleDispatch{}, false, nil
		}
		return executionbiz.RoleDispatch{}, false, err
	}
	if dispatch.Status == executionbiz.RoleDispatchSettled {
		return dispatch, false, nil
	}
	if dispatch.Status != executionbiz.RoleDispatchDispatched {
		return executionbiz.RoleDispatch{}, false, nil
	}
	if _, err := s.writeDB.ExecContext(ctx, `
UPDATE workspace_tutti_role_dispatches
SET status = 'settled', settled_at_unix_ms = ?, updated_at_unix_ms = ?
WHERE workspace_id = ? AND dispatch_id = ? AND status = 'dispatched'
`, unixMs(now), unixMs(now), workspaceID, dispatch.ID); err != nil {
		return executionbiz.RoleDispatch{}, false, err
	}
	dispatch.Status = executionbiz.RoleDispatchSettled
	dispatch.SettledAt = now.UTC()
	return dispatch, true, nil
}

// FailTuttiModeRoleDispatch records a delegated launch failure.
func (s *SQLiteStore) FailTuttiModeRoleDispatch(
	ctx context.Context,
	workspaceID string,
	dispatchID string,
	reason string,
	now time.Time,
) error {
	_, err := s.writeDB.ExecContext(ctx, `
UPDATE workspace_tutti_role_dispatches
SET status = 'failed', failure_reason = ?, updated_at_unix_ms = ?
WHERE workspace_id = ? AND dispatch_id = ? AND status IN ('prepared', 'dispatched')
`, strings.TrimSpace(reason), unixMs(now), workspaceID, dispatchID)
	return err
}

// GetTuttiModeRoleDispatch returns one durable dispatch row.
func (s *SQLiteStore) GetTuttiModeRoleDispatch(
	ctx context.Context,
	workspaceID string,
	dispatchID string,
) (executionbiz.RoleDispatch, error) {
	return s.getTuttiModeRoleDispatch(ctx, workspaceID, dispatchID)
}

func (s *SQLiteStore) getTuttiModeRoleDispatch(
	ctx context.Context,
	workspaceID string,
	dispatchID string,
) (executionbiz.RoleDispatch, error) {
	return scanTuttiModeRoleDispatch(s.readDB.QueryRowContext(ctx, roleDispatchSelect+`
WHERE workspace_id = ? AND dispatch_id = ?
`, workspaceID, dispatchID))
}

func (s *SQLiteStore) getTuttiModeRoleDispatchByTurn(
	ctx context.Context,
	workspaceID string,
	sessionID string,
	turnID string,
) (executionbiz.RoleDispatch, error) {
	return scanTuttiModeRoleDispatch(s.readDB.QueryRowContext(ctx, roleDispatchSelect+`
WHERE workspace_id = ? AND session_id = ? AND turn_id = ?
`, workspaceID, sessionID, turnID))
}

const roleDispatchSelect = `
SELECT workspace_id, dispatch_id, execution_id, issue_id, checkpoint_id,
       graph_revision, loop_round, role, decision, architecture_session_id,
       agent_target_id, model, reasoning_effort, session_id, client_submit_id,
       turn_id, status, failure_reason, created_at_unix_ms,
       updated_at_unix_ms, settled_at_unix_ms
FROM workspace_tutti_role_dispatches
`

func scanTuttiModeRoleDispatch(
	scanner rowScanner,
) (executionbiz.RoleDispatch, error) {
	var dispatch executionbiz.RoleDispatch
	var decision string
	var createdAt, updatedAt, settledAt int64
	err := scanner.Scan(
		&dispatch.WorkspaceID, &dispatch.ID, &dispatch.ExecutionID,
		&dispatch.IssueID, &dispatch.CheckpointID, &dispatch.GraphRevision,
		&dispatch.Round, &dispatch.Role, &decision,
		&dispatch.ArchitectureSessionID, &dispatch.AgentTargetID,
		&dispatch.Model, &dispatch.ReasoningEffort, &dispatch.SessionID,
		&dispatch.ClientSubmitID, &dispatch.TurnID, &dispatch.Status,
		&dispatch.FailureReason, &createdAt, &updatedAt, &settledAt,
	)
	if err != nil {
		return executionbiz.RoleDispatch{}, err
	}
	dispatch.Decision = executionbiz.LoopDecision(decision)
	dispatch.CreatedAt = time.UnixMilli(createdAt).UTC()
	dispatch.UpdatedAt = time.UnixMilli(updatedAt).UTC()
	dispatch.SettledAt = optionalTuttiModeExecutionTime(settledAt)
	return dispatch, nil
}

// PrepareTuttiModeRoleSettledWake queues a main wake after one delegated role
// settles so the source session can apply the next graph step.
func (s *SQLiteStore) PrepareTuttiModeRoleSettledWake(
	ctx context.Context,
	workspaceID string,
	issueID string,
	now time.Time,
) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var executionID, checkpointID string
	err = tx.QueryRowContext(ctx, `
SELECT e.execution_id, c.checkpoint_id
FROM workspace_tutti_executions e
JOIN workspace_tutti_execution_checkpoints c
  ON c.workspace_id = e.workspace_id AND c.execution_id = e.execution_id
 AND c.status = 'active'
WHERE e.workspace_id = ? AND e.issue_id = ?
`, strings.TrimSpace(workspaceID), strings.TrimSpace(issueID)).Scan(
		&executionID, &checkpointID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var nextSequence int64
	if err := tx.QueryRowContext(ctx, `
SELECT COALESCE(MAX(wake_sequence), 0) + 1
FROM workspace_tutti_execution_wakes
WHERE workspace_id = ? AND execution_id = ? AND checkpoint_id = ?
  AND target_kind = 'main'
`, workspaceID, executionID, checkpointID).Scan(&nextSequence); err != nil {
		return err
	}
	if err := prepareTuttiModeMainWakeSequenceTx(
		ctx, tx, workspaceID, executionID,
		executionbiz.Checkpoint{
			ID:          checkpointID,
			ExecutionID: executionID,
			Status:      executionbiz.CheckpointStatusActive,
			Kind:        executionbiz.CheckpointKindAllTasksTerminal,
		},
		nextSequence, now, now,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// ListPreparedTuttiModeRoleDispatches returns role dispatches whose launch never
// completed, so recovery can dispatch them exactly once.
func (s *SQLiteStore) ListPreparedTuttiModeRoleDispatches(
	ctx context.Context,
	workspaceID string,
) ([]executionbiz.RoleDispatch, error) {
	rows, err := s.readDB.QueryContext(ctx, roleDispatchSelect+`
WHERE workspace_id = ? AND status = 'prepared'
ORDER BY created_at_unix_ms, dispatch_id
`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list prepared role dispatches: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var dispatches []executionbiz.RoleDispatch
	for rows.Next() {
		dispatch, err := scanTuttiModeRoleDispatch(rows)
		if err != nil {
			return nil, err
		}
		dispatches = append(dispatches, dispatch)
	}
	return dispatches, rows.Err()
}
