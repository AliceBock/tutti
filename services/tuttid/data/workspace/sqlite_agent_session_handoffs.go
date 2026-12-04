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
	// Handoff is a pairing, not a fork: if the source's handoff group already
	// contains a live session for the requested target (e.g. A->B, then B->A's
	// agent), point at that session instead of reserving a new one.
	var existingID string
	err := s.writeDB.QueryRowContext(ctx, `
WITH RECURSIVE paired(session_id) AS (
  SELECT ?
  UNION
  SELECT CASE
    WHEN h.source_agent_session_id = p.session_id THEN h.target_agent_session_id
    ELSE h.source_agent_session_id
  END
  FROM agent_session_handoffs AS h
  JOIN paired AS p
    ON h.workspace_id = ?
   AND (h.source_agent_session_id = p.session_id OR h.target_agent_session_id = p.session_id)
)
SELECT s.agent_session_id
FROM paired AS p
JOIN workspace_agent_sessions AS s
  ON s.workspace_id = ?
 AND s.agent_session_id = p.session_id
 AND s.deleted_at_unix_ms = 0
WHERE p.session_id != ?
  AND s.agent_target_id = ?
  AND EXISTS (
    SELECT 1 FROM workspace_agent_sessions AS src
    WHERE src.workspace_id = ? AND src.agent_session_id = ? AND src.deleted_at_unix_ms = 0
  )
ORDER BY s.created_at_unix_ms ASC, s.agent_session_id ASC
LIMIT 1
`, sourceID, workspaceID, workspaceID, sourceID, targetID, workspaceID, sourceID).Scan(&existingID)
	if err == nil && existingID != "" {
		return existingID, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("find paired agent session handoff: %w", err)
	}
	var destinationID string
	err = s.writeDB.QueryRowContext(ctx, `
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

// ListPairedAgentSessionHandoffIDs returns every other non-deleted session ID
// in the same workspace transitively linked to agentSessionID through
// agent_session_handoffs.
func (s *SQLiteStore) ListPairedAgentSessionHandoffIDs(ctx context.Context, workspaceID, agentSessionID string) ([]string, error) {
	rows, err := s.writeDB.QueryContext(ctx, `
WITH RECURSIVE paired(session_id) AS (
  SELECT ?
  UNION
  SELECT CASE
    WHEN h.source_agent_session_id = p.session_id THEN h.target_agent_session_id
    ELSE h.source_agent_session_id
  END
  FROM agent_session_handoffs AS h
  JOIN paired AS p
    ON h.workspace_id = ?
   AND (h.source_agent_session_id = p.session_id OR h.target_agent_session_id = p.session_id)
)
SELECT p.session_id
FROM paired AS p
JOIN workspace_agent_sessions AS s
  ON s.workspace_id = ?
 AND s.agent_session_id = p.session_id
 AND s.deleted_at_unix_ms = 0
WHERE p.session_id != ?
ORDER BY p.session_id ASC
`, agentSessionID, workspaceID, workspaceID, agentSessionID)
	if err != nil {
		return nil, fmt.Errorf("list paired agent session handoffs: %w", err)
	}
	defer rows.Close()

	var paired []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan paired agent session handoff: %w", err)
		}
		if id != "" {
			paired = append(paired, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate paired agent session handoffs: %w", err)
	}
	return paired, nil
}
