package workspace

import (
	"context"
	"fmt"
	"time"
)

func (s *SQLiteStore) applyWorkspaceTuttiModeLoopV7(ctx context.Context) error {
	applied, err := s.hasMigration(ctx, schemaMigrationWorkspaceTuttiModeLoopV7)
	if err != nil || applied {
		return err
	}
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin Tutti mode loop migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
CREATE TABLE workspace_tutti_execution_loop_states (
  workspace_id TEXT NOT NULL,
  execution_id TEXT NOT NULL,
  current_round INTEGER NOT NULL DEFAULT 0 CHECK (current_round >= 0),
  max_rounds INTEGER NOT NULL DEFAULT 2 CHECK (max_rounds > 0),
  execution_mode TEXT NOT NULL DEFAULT 'single_agent'
    CHECK (execution_mode IN ('single_agent', 'multi_agent')),
  gate_mode TEXT NOT NULL DEFAULT 'confirm_each_transition'
    CHECK (gate_mode IN ('confirm_each_transition', 'auto_until_decision_or_cap')),
  last_verdict TEXT NOT NULL DEFAULT ''
    CHECK (last_verdict IN ('', 'goal_satisfied', 'more_work_required', 'inconclusive')),
  pending_gate TEXT NOT NULL DEFAULT ''
    CHECK (pending_gate IN ('', 'review_verdict', 'cap_reached')),
  last_decision TEXT NOT NULL DEFAULT ''
    CHECK (last_decision IN ('', 'direct_repair', 'architecture_then_repair', 'stop_for_manual')),
  roles_signature TEXT NOT NULL DEFAULT '',
  updated_at_unix_ms INTEGER NOT NULL,
  PRIMARY KEY (workspace_id, execution_id),
  FOREIGN KEY (workspace_id, execution_id)
    REFERENCES workspace_tutti_executions(workspace_id, execution_id) ON DELETE CASCADE
);

CREATE TABLE workspace_tutti_loop_decision_mutations (
  workspace_id TEXT NOT NULL,
  execution_id TEXT NOT NULL,
  issue_id TEXT NOT NULL,
  actor_id TEXT NOT NULL,
  request_id TEXT NOT NULL,
  input_sha256 TEXT NOT NULL CHECK (length(input_sha256) = 64),
  checkpoint_id TEXT NOT NULL,
  expected_graph_revision INTEGER NOT NULL CHECK (expected_graph_revision > 0),
  result_json TEXT NOT NULL,
  created_at_unix_ms INTEGER NOT NULL,
  PRIMARY KEY (workspace_id, actor_id, issue_id, request_id),
  UNIQUE (workspace_id, execution_id, request_id),
  FOREIGN KEY (workspace_id, execution_id, checkpoint_id)
    REFERENCES workspace_tutti_execution_checkpoints(
      workspace_id, execution_id, checkpoint_id
    ) ON DELETE CASCADE
);

INSERT INTO tuttid_schema_migrations (id, applied_at_unix_ms)
VALUES (?, ?)
`, schemaMigrationWorkspaceTuttiModeLoopV7, unixMs(time.Now().UTC())); err != nil {
		return fmt.Errorf("migrate Tutti mode loop state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit Tutti mode loop migration: %w", err)
	}
	return nil
}
