package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
)

// GetTuttiModeLoopState returns the durable goal-loop state for one Issue.
func (s *SQLiteStore) GetTuttiModeLoopState(
	ctx context.Context,
	workspaceID string,
	issueID string,
) (executionbiz.LoopState, bool, error) {
	state, err := scanTuttiModeLoopState(s.readDB.QueryRowContext(ctx, `
SELECT l.workspace_id, l.execution_id, l.current_round, l.max_rounds,
       l.execution_mode, l.gate_mode, l.last_verdict, l.pending_gate,
       l.last_decision, l.roles_signature, l.updated_at_unix_ms,
       COALESCE(c.checkpoint_id, ''), COALESCE(c.graph_revision, 0)
FROM workspace_tutti_execution_loop_states l
JOIN workspace_tutti_executions e
  ON e.workspace_id = l.workspace_id AND e.execution_id = l.execution_id
LEFT JOIN workspace_tutti_execution_checkpoints c
  ON c.workspace_id = e.workspace_id AND c.execution_id = e.execution_id
 AND c.status = 'active'
WHERE l.workspace_id = ? AND e.issue_id = ?
`, strings.TrimSpace(workspaceID), strings.TrimSpace(issueID)))
	if errors.Is(err, sql.ErrNoRows) {
		return executionbiz.LoopState{}, false, nil
	}
	if err != nil {
		return executionbiz.LoopState{}, false, err
	}
	return state, true, nil
}

// AdmitTuttiModeLoopDecision records one typed review-to-repair decision. It is
// idempotent by request identity and never advances the round twice.
func (s *SQLiteStore) AdmitTuttiModeLoopDecision(
	ctx context.Context,
	admission executionbiz.LoopDecisionAdmission,
) (executionbiz.LoopDecisionResult, error) {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return executionbiz.LoopDecisionResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if replay, found, err := readLoopDecisionMutationTx(
		ctx, tx, admission,
	); err != nil || found {
		return replay, err
	}
	executionID, checkpointID, graphRevision, err := getLoopDecisionFenceTx(
		ctx, tx, admission,
	)
	if err != nil {
		return executionbiz.LoopDecisionResult{}, err
	}
	state, err := scanTuttiModeLoopState(tx.QueryRowContext(ctx, `
SELECT l.workspace_id, l.execution_id, l.current_round, l.max_rounds,
       l.execution_mode, l.gate_mode, l.last_verdict, l.pending_gate,
       l.last_decision, l.roles_signature, l.updated_at_unix_ms,
       COALESCE(c.checkpoint_id, ''), COALESCE(c.graph_revision, 0)
FROM workspace_tutti_execution_loop_states l
LEFT JOIN workspace_tutti_execution_checkpoints c
  ON c.workspace_id = l.workspace_id AND c.execution_id = l.execution_id
 AND c.status = 'active'
WHERE l.workspace_id = ? AND l.execution_id = ?
`, admission.WorkspaceID, executionID))
	if err != nil {
		return executionbiz.LoopDecisionResult{}, executionbiz.ErrLoopDecisionRejected
	}
	if state.PendingGate == executionbiz.GateKindNone ||
		!state.PendingGate.Allows(admission.Decision) {
		return executionbiz.LoopDecisionResult{}, executionbiz.ErrLoopDecisionRejected
	}
	if checkpointID != admission.CheckpointID ||
		graphRevision != admission.ExpectedGraphRevision {
		return executionbiz.LoopDecisionResult{}, executionbiz.ErrLoopDecisionRejected
	}
	if err := callLoopDecisionStep(admission.BeforeStep, "decision"); err != nil {
		return executionbiz.LoopDecisionResult{}, err
	}
	advance := 0
	if admission.Decision.AdvancesRound() {
		advance = 1
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE workspace_tutti_execution_loop_states
SET current_round = current_round + ?, pending_gate = '',
    last_decision = ?, updated_at_unix_ms = ?
WHERE workspace_id = ? AND execution_id = ?
`, advance, string(admission.Decision), unixMs(admission.Now),
		admission.WorkspaceID, executionID); err != nil {
		return executionbiz.LoopDecisionResult{}, err
	}
	nextRound := state.CurrentRound + advance
	response := executionbiz.LoopDecisionResult{
		ExecutionID: executionID,
		Round:       nextRound,
		Decision:    admission.Decision,
		PendingGate: executionbiz.GateKindNone,
	}
	raw, err := json.Marshal(response)
	if err != nil {
		return executionbiz.LoopDecisionResult{}, err
	}
	if err := callLoopDecisionStep(admission.BeforeStep, "ledger"); err != nil {
		return executionbiz.LoopDecisionResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO workspace_tutti_loop_decision_mutations (
  workspace_id, execution_id, issue_id, actor_id, request_id, input_sha256,
  checkpoint_id, expected_graph_revision, result_json, created_at_unix_ms
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, admission.WorkspaceID, executionID, admission.IssueID, admission.ActorID,
		admission.RequestID, admission.InputSHA256, admission.CheckpointID,
		admission.ExpectedGraphRevision, string(raw), unixMs(admission.Now)); err != nil {
		if isSQLiteUniqueConstraintError(err) {
			return executionbiz.LoopDecisionResult{},
				executionbiz.ErrLoopDecisionRejected
		}
		return executionbiz.LoopDecisionResult{}, err
	}
	if err := callLoopDecisionStep(admission.BeforeStep, "audit"); err != nil {
		return executionbiz.LoopDecisionResult{}, err
	}
	if err := insertGoalReviewAuditTx(
		ctx, tx,
		executionbiz.GoalReview{
			WorkspaceID: admission.WorkspaceID,
			ExecutionID: executionID,
			ID:          "",
		},
		"loop_decision", admission.ActorID, string(admission.Decision),
		"loop-decision:"+admission.RequestID, admission.Now,
	); err != nil {
		return executionbiz.LoopDecisionResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return executionbiz.LoopDecisionResult{}, err
	}
	return response, nil
}

// recordVerdictLoopStateTx folds the reviewer verdict into the loop state so
// the next gate (or the cap) is durable before any wake is dispatched.
func recordVerdictLoopStateTx(
	ctx context.Context,
	tx *sql.Tx,
	workspaceID string,
	executionID string,
	verdict executionbiz.GoalReviewVerdict,
	settings executionbiz.LoopSettings,
	now time.Time,
) error {
	settings = executionbiz.NormalizeLoopSettings(settings)
	var currentRound int
	err := tx.QueryRowContext(ctx, `
SELECT current_round
FROM workspace_tutti_execution_loop_states
WHERE workspace_id = ? AND execution_id = ?
`, workspaceID, executionID).Scan(&currentRound)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		currentRound = 0
	case err != nil:
		return fmt.Errorf("read loop state for verdict: %w", err)
	}
	// The live profile cap is authoritative: a mid-loop maxRounds change must
	// apply on the very next verdict even when the durable row is older.
	maxRounds := settings.MaxRounds
	pendingGate := executionbiz.PendingGateAfterVerdict(verdict, currentRound, maxRounds)
	_, err = tx.ExecContext(ctx, `
INSERT INTO workspace_tutti_execution_loop_states (
  workspace_id, execution_id, current_round, max_rounds, execution_mode,
  gate_mode, last_verdict, pending_gate, roles_signature, updated_at_unix_ms
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(workspace_id, execution_id) DO UPDATE SET
  max_rounds = excluded.max_rounds,
  execution_mode = excluded.execution_mode,
  gate_mode = excluded.gate_mode,
  last_verdict = excluded.last_verdict,
  pending_gate = excluded.pending_gate,
  roles_signature = excluded.roles_signature,
  updated_at_unix_ms = excluded.updated_at_unix_ms
`, workspaceID, executionID, currentRound, maxRounds, settings.ExecutionMode,
		settings.GateMode, string(verdict), string(pendingGate),
		settings.RolesSignature, unixMs(now))
	if err != nil {
		return fmt.Errorf("record loop verdict state: %w", err)
	}
	return nil
}

func getLoopDecisionFenceTx(
	ctx context.Context,
	tx *sql.Tx,
	admission executionbiz.LoopDecisionAdmission,
) (string, string, int64, error) {
	var executionID, checkpointID, sourceSessionID string
	var graphRevision int64
	err := tx.QueryRowContext(ctx, `
SELECT e.execution_id, c.checkpoint_id, c.graph_revision, e.source_session_id
FROM workspace_tutti_executions e
JOIN workspace_tutti_execution_checkpoints c
  ON c.workspace_id = e.workspace_id AND c.execution_id = e.execution_id
 AND c.status = 'active'
WHERE e.workspace_id = ? AND e.issue_id = ?
`, admission.WorkspaceID, admission.IssueID).Scan(
		&executionID, &checkpointID, &graphRevision, &sourceSessionID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", 0, executionbiz.ErrLoopDecisionRejected
	}
	if err != nil {
		return "", "", 0, err
	}
	if strings.TrimSpace(admission.SourceSessionID) != "" &&
		strings.TrimSpace(sourceSessionID) != strings.TrimSpace(admission.SourceSessionID) {
		return "", "", 0, executionbiz.ErrLoopDecisionRejected
	}
	return executionID, checkpointID, graphRevision, nil
}

func readLoopDecisionMutationTx(
	ctx context.Context,
	tx *sql.Tx,
	admission executionbiz.LoopDecisionAdmission,
) (executionbiz.LoopDecisionResult, bool, error) {
	var persistedActor, persistedDigest, raw string
	err := tx.QueryRowContext(ctx, `
SELECT actor_id, input_sha256, result_json
FROM workspace_tutti_loop_decision_mutations
WHERE workspace_id = ? AND issue_id = ? AND request_id = ?
`, admission.WorkspaceID, admission.IssueID, admission.RequestID).Scan(
		&persistedActor, &persistedDigest, &raw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return executionbiz.LoopDecisionResult{}, false, nil
	}
	if err != nil {
		return executionbiz.LoopDecisionResult{}, false, err
	}
	if persistedActor != admission.ActorID || persistedDigest != admission.InputSHA256 {
		return executionbiz.LoopDecisionResult{}, false,
			executionbiz.ErrLoopDecisionRejected
	}
	var result executionbiz.LoopDecisionResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return executionbiz.LoopDecisionResult{}, false, err
	}
	result.Replayed = true
	return result, true, nil
}

func scanTuttiModeLoopState(scanner rowScanner) (executionbiz.LoopState, error) {
	var state executionbiz.LoopState
	var lastVerdict, pendingGate, lastDecision string
	var updatedAt int64
	err := scanner.Scan(
		&state.WorkspaceID, &state.ExecutionID, &state.CurrentRound,
		&state.MaxRounds, &state.ExecutionMode, &state.GateMode, &lastVerdict,
		&pendingGate, &lastDecision, &state.RolesSignature, &updatedAt,
		&state.CheckpointID, &state.GraphRevision,
	)
	if err != nil {
		return executionbiz.LoopState{}, err
	}
	state.LastVerdict = executionbiz.GoalReviewVerdict(lastVerdict)
	state.PendingGate = executionbiz.GateKind(pendingGate)
	state.LastDecision = executionbiz.LoopDecision(lastDecision)
	state.UpdatedAt = time.UnixMilli(updatedAt).UTC()
	return state, nil
}

func callLoopDecisionStep(hook func(string) error, step string) error {
	if hook == nil {
		return nil
	}
	return hook(step)
}
