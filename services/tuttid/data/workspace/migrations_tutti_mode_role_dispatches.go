package workspace

import (
	"context"
	"fmt"
	"time"
)

func (s *SQLiteStore) applyWorkspaceTuttiModeRoleDispatchesV8(ctx context.Context) error {
	applied, err := s.hasMigration(ctx, schemaMigrationWorkspaceTuttiModeRoleDispatchesV8)
	if err != nil || applied {
		return err
	}
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin Tutti mode role dispatch migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
CREATE TABLE workspace_tutti_role_dispatches (
  workspace_id TEXT NOT NULL,
  dispatch_id TEXT NOT NULL,
  execution_id TEXT NOT NULL,
  issue_id TEXT NOT NULL,
  checkpoint_id TEXT NOT NULL,
  graph_revision INTEGER NOT NULL CHECK (graph_revision > 0),
  loop_round INTEGER NOT NULL CHECK (loop_round >= 0),
  role TEXT NOT NULL,
  decision TEXT NOT NULL
    CHECK (decision IN ('direct_repair', 'architecture_then_repair', 'stop_for_manual')),
  architecture_session_id TEXT NOT NULL DEFAULT '',
  agent_target_id TEXT NOT NULL,
  model TEXT NOT NULL DEFAULT '',
  reasoning_effort TEXT NOT NULL DEFAULT '',
  session_id TEXT NOT NULL,
  client_submit_id TEXT NOT NULL,
  turn_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'prepared'
    CHECK (status IN ('prepared', 'dispatched', 'settled', 'failed')),
  failure_reason TEXT NOT NULL DEFAULT '',
  created_at_unix_ms INTEGER NOT NULL,
  updated_at_unix_ms INTEGER NOT NULL,
  settled_at_unix_ms INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (workspace_id, dispatch_id),
  UNIQUE (workspace_id, client_submit_id),
  UNIQUE (workspace_id, session_id),
  FOREIGN KEY (workspace_id, execution_id)
    REFERENCES workspace_tutti_executions(workspace_id, execution_id) ON DELETE CASCADE,
  FOREIGN KEY (workspace_id, execution_id, checkpoint_id)
    REFERENCES workspace_tutti_execution_checkpoints(
      workspace_id, execution_id, checkpoint_id
    ) ON DELETE CASCADE
);

CREATE INDEX idx_workspace_tutti_role_dispatches_status
  ON workspace_tutti_role_dispatches(workspace_id, status, updated_at_unix_ms);

INSERT INTO tuttid_schema_migrations (id, applied_at_unix_ms)
VALUES (?, ?)
`, schemaMigrationWorkspaceTuttiModeRoleDispatchesV8, unixMs(time.Now().UTC())); err != nil {
		return fmt.Errorf("migrate Tutti mode role dispatches: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit Tutti mode role dispatch migration: %w", err)
	}
	return nil
}
