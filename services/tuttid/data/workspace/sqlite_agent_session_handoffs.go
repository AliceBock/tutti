package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const schemaMigrationAgentSessionHandoffs = "agent_session_handoffs_v1"

func (s *SQLiteStore) applyAgentSessionHandoffs(ctx context.Context) error {
	_, err := s.writeDB.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS agent_session_handoffs (
  workspace_id TEXT NOT NULL,
  source_agent_session_id TEXT NOT NULL,
  target_agent_target_id TEXT NOT NULL,
  target_agent_session_id TEXT NOT NULL,
  PRIMARY KEY (workspace_id, source_agent_session_id, target_agent_target_id)
);
INSERT OR IGNORE INTO tuttid_schema_migrations (id, applied_at_unix_ms)
VALUES (?, ?);
`, schemaMigrationAgentSessionHandoffs, unixMs(time.Now().UTC()))
	if err != nil {
		return fmt.Errorf("migrate agent session handoffs: %w", err)
	}
	return nil
}

// ReserveAgentSessionHandoff returns the durable destination ID. A reservation
// can precede session creation, so retries keep the ID unless it was deleted.
func (s *SQLiteStore) ReserveAgentSessionHandoff(ctx context.Context, workspaceID, sourceID, targetID string) (string, error) {
	var destinationID string
	err := s.writeDB.QueryRowContext(ctx, `
INSERT INTO agent_session_handoffs (workspace_id, source_agent_session_id, target_agent_target_id, target_agent_session_id)
SELECT workspace_id, agent_session_id, ?, ?
FROM workspace_agent_sessions
WHERE workspace_id = ? AND agent_session_id = ? AND deleted_at_unix_ms = 0
ON CONFLICT (workspace_id, source_agent_session_id, target_agent_target_id) DO UPDATE SET
  target_agent_session_id = CASE WHEN EXISTS (
    SELECT 1 FROM workspace_agent_sessions AS target
    WHERE target.workspace_id = agent_session_handoffs.workspace_id
      AND target.agent_session_id = agent_session_handoffs.target_agent_session_id
      AND target.deleted_at_unix_ms > 0
  ) THEN excluded.target_agent_session_id ELSE agent_session_handoffs.target_agent_session_id END
RETURNING target_agent_session_id
`, targetID, uuid.NewString(), workspaceID, sourceID).Scan(&destinationID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reserve agent session handoff: %w", err)
	}
	return destinationID, nil
}
