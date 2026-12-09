package workspace

import (
	"context"
	"encoding/json"
)

const schemaMigrationHandoffOrdinalBackfill = "agent_session_handoff_ordinals_backfill_v1"

func (s *SQLiteStore) backfillAgentSessionHandoffOrdinals(ctx context.Context) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var applied bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM tuttid_schema_migrations WHERE id = ?)", schemaMigrationHandoffOrdinalBackfill).Scan(&applied); err != nil || applied {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT DISTINCT workspace_id FROM agent_session_handoffs")
	if err != nil {
		return err
	}
	defer rows.Close()
	var workspaces []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		workspaces = append(workspaces, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, workspaceID := range workspaces {
		groups, err := queryLiveAgentSessionHandoffGroupIDs(ctx, tx, workspaceID)
		if err != nil {
			return err
		}
		if len(groups) == 0 {
			continue
		}
		groupJSON, err := json.Marshal(groups)
		if err != nil {
			return err
		}
		// Find duplicate targets within each live group. Historical links are
		// used only for the high-water mark, including abandoned reservations.
		if _, err := tx.ExecContext(ctx, `
WITH RECURSIVE live(session_id, group_id) AS (
  SELECT key, value FROM json_each(?1)
), duplicates(group_id, target_id) AS (
  SELECT l.group_id, a.agent_target_id
  FROM live l JOIN workspace_agent_sessions a ON a.workspace_id = ?2 AND a.agent_session_id = l.session_id
  WHERE a.agent_target_id <> ''
  GROUP BY l.group_id, a.agent_target_id HAVING COUNT(*) > 1
), paired(group_id, session_id) AS (
  SELECT DISTINCT group_id, group_id FROM duplicates
  UNION
  SELECT p.group_id, CASE WHEN h.source_agent_session_id = p.session_id THEN h.target_agent_session_id ELSE h.source_agent_session_id END
  FROM paired p JOIN agent_session_handoffs h
    ON h.workspace_id = ?2 AND (h.source_agent_session_id = p.session_id OR h.target_agent_session_id = p.session_id)
), previous AS (
  SELECT p.group_id, o.target_id, MAX(o.ordinal) AS last
  FROM paired p JOIN agent_session_handoff_ordinals o ON o.workspace_id = ?2 AND o.session_id = p.session_id
  GROUP BY p.group_id, o.target_id
)
INSERT INTO agent_session_handoff_ordinals (workspace_id, session_id, target_id, ordinal)
SELECT ?2, l.session_id, a.agent_target_id,
       COALESCE(p.last, 0) + ROW_NUMBER() OVER (
         PARTITION BY l.group_id, a.agent_target_id ORDER BY a.created_at_unix_ms, l.session_id
       )
FROM live l
JOIN workspace_agent_sessions a ON a.workspace_id = ?2 AND a.agent_session_id = l.session_id
JOIN duplicates d ON d.group_id = l.group_id AND d.target_id = a.agent_target_id
LEFT JOIN previous p ON p.group_id = d.group_id AND p.target_id = d.target_id
WHERE NOT EXISTS (
  SELECT 1 FROM agent_session_handoff_ordinals o WHERE o.workspace_id = ?2 AND o.session_id = l.session_id
)
`, string(groupJSON), workspaceID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO tuttid_schema_migrations (id, applied_at_unix_ms) VALUES (?, unixepoch() * 1000)",
		schemaMigrationHandoffOrdinalBackfill); err != nil {
		return err
	}
	return tx.Commit()
}
