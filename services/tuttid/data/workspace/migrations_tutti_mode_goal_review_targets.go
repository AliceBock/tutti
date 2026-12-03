package workspace

import (
	"context"
	"fmt"
	"time"
)

func (s *SQLiteStore) applyWorkspaceTuttiModeGoalReviewTargetsV9(ctx context.Context) error {
	applied, err := s.hasMigration(ctx, schemaMigrationWorkspaceTuttiModeGoalReviewTargetsV9)
	if err != nil || applied {
		return err
	}
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin Goal Review target migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
ALTER TABLE workspace_tutti_goal_reviews
  ADD COLUMN plan_revision_id TEXT NOT NULL DEFAULT '';
ALTER TABLE workspace_tutti_goal_reviews
  ADD COLUMN baseline_ref TEXT NOT NULL DEFAULT '';
ALTER TABLE workspace_tutti_goal_reviews
  ADD COLUMN worktree_path TEXT NOT NULL DEFAULT '';

INSERT INTO tuttid_schema_migrations (id, applied_at_unix_ms)
VALUES (?, ?)
`, schemaMigrationWorkspaceTuttiModeGoalReviewTargetsV9, unixMs(time.Now().UTC())); err != nil {
		return fmt.Errorf("migrate Goal Review target snapshot: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit Goal Review target migration: %w", err)
	}
	return nil
}
