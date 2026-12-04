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

// ListAgentSessionHandoffGroupIDs returns a deterministic canonical group ID
// for each requested non-deleted session that belongs to a live handoff group
// of two or more non-deleted sessions in the same workspace. Sessions without
// any live handoff partner are omitted from the returned map.
func (s *SQLiteStore) ListAgentSessionHandoffGroupIDs(
	ctx context.Context,
	workspaceID string,
	sessionIDs []string,
) (map[string]string, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	wanted := make(map[string]struct{}, len(sessionIDs))
	for _, id := range sessionIDs {
		if id != "" {
			wanted[id] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return nil, nil
	}
	rows, err := s.writeDB.QueryContext(ctx, `
SELECT h.source_agent_session_id, h.target_agent_session_id
FROM agent_session_handoffs AS h
JOIN workspace_agent_sessions AS src
  ON src.workspace_id = h.workspace_id
 AND src.agent_session_id = h.source_agent_session_id
 AND src.deleted_at_unix_ms = 0
JOIN workspace_agent_sessions AS dst
  ON dst.workspace_id = h.workspace_id
 AND dst.agent_session_id = h.target_agent_session_id
 AND dst.deleted_at_unix_ms = 0
WHERE h.workspace_id = ?
`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list agent session handoff groups: %w", err)
	}
	defer rows.Close()

	parent := make(map[string]string)
	var find func(string) string
	find = func(id string) string {
		root, ok := parent[id]
		if !ok {
			parent[id] = id
			return id
		}
		if root != id {
			parent[id] = find(root)
		}
		return parent[id]
	}
	union := func(a, b string) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}
	for rows.Next() {
		var srcID, dstID string
		if err := rows.Scan(&srcID, &dstID); err != nil {
			return nil, fmt.Errorf("scan agent session handoff edge: %w", err)
		}
		if srcID == "" || dstID == "" || srcID == dstID {
			continue
		}
		union(srcID, dstID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate agent session handoff edges: %w", err)
	}
	if len(parent) == 0 {
		return nil, nil
	}
	groupSizes := make(map[string]int, len(parent))
	for id := range parent {
		groupSizes[find(id)]++
	}
	result := make(map[string]string)
	for id := range wanted {
		if _, ok := parent[id]; !ok {
			continue
		}
		root := find(id)
		if groupSizes[root] >= 2 {
			result[id] = root
		}
	}
	return result, nil
}
