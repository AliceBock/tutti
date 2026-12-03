package workspace

import (
	"context"
	"fmt"
	"time"
)

func (s *SQLiteStore) applyWorkspaceOrchestratorRoleProfilesV1(ctx context.Context) error {
	applied, err := s.hasMigration(ctx, schemaMigrationWorkspaceOrchestratorRoleProfilesV1)
	if err != nil || applied {
		return err
	}
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin workspace orchestrator role profile migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
CREATE TABLE workspace_orchestrator_role_profiles (
  workspace_id TEXT PRIMARY KEY,
  execution_mode TEXT NOT NULL CHECK (execution_mode IN ('single_agent', 'multi_agent')),
  max_loop_rounds INTEGER NOT NULL CHECK (max_loop_rounds > 0),
  gate_mode TEXT NOT NULL CHECK (gate_mode IN ('confirm_each_transition', 'auto_until_decision_or_cap')),
  roles_json TEXT NOT NULL DEFAULT '{}',
  updated_at_unix_ms INTEGER NOT NULL,
  FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
);

INSERT INTO tuttid_schema_migrations (id, applied_at_unix_ms)
VALUES (?, ?)
`, schemaMigrationWorkspaceOrchestratorRoleProfilesV1, unixMs(time.Now().UTC())); err != nil {
		return fmt.Errorf("migrate workspace orchestrator role profiles: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit workspace orchestrator role profile migration: %w", err)
	}
	return nil
}
