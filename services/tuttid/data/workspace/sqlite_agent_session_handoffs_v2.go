package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	workspacebiz "github.com/tutti-os/tutti/services/tuttid/biz/workspace"
)

const schemaMigrationAgentSessionHandoffsV2 = "agent_session_handoffs_v2"

func (s *SQLiteStore) applyAgentSessionHandoffsV2(ctx context.Context) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var applied bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM tuttid_schema_migrations WHERE id = ?)", schemaMigrationAgentSessionHandoffsV2).Scan(&applied); err != nil || applied {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
ALTER TABLE agent_session_handoffs RENAME TO agent_session_handoffs_v1;
CREATE TABLE agent_session_handoffs (
  workspace_id TEXT NOT NULL,
  source_agent_session_id TEXT NOT NULL,
  target_agent_target_id TEXT NOT NULL,
  target_agent_session_id TEXT NOT NULL,
  request_id TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (workspace_id, source_agent_session_id, target_agent_target_id, request_id)
);
INSERT INTO agent_session_handoffs (workspace_id, source_agent_session_id, target_agent_target_id, target_agent_session_id)
SELECT workspace_id, source_agent_session_id, target_agent_target_id, target_agent_session_id
FROM agent_session_handoffs_v1;
DROP TABLE agent_session_handoffs_v1;
CREATE INDEX idx_agent_session_handoffs_target ON agent_session_handoffs (workspace_id, target_agent_session_id);
CREATE TABLE agent_session_handoff_ordinals (
  workspace_id TEXT NOT NULL, session_id TEXT NOT NULL, target_id TEXT NOT NULL, ordinal INTEGER NOT NULL,
  PRIMARY KEY (workspace_id, session_id)
);
INSERT INTO tuttid_schema_migrations (id, applied_at_unix_ms) VALUES (?, unixepoch() * 1000);
`, schemaMigrationAgentSessionHandoffsV2); err != nil {
		return err
	}
	return tx.Commit()
}

const handoffConnectedSessions = `
WITH RECURSIVE paired(id) AS (
  SELECT ?
  UNION
  SELECT CASE WHEN h.source_agent_session_id = p.id THEN h.target_agent_session_id ELSE h.source_agent_session_id END
  FROM agent_session_handoffs h
  JOIN paired p ON h.workspace_id = ? AND (h.source_agent_session_id = p.id OR h.target_agent_session_id = p.id)
)
`

// ReserveNewAgentSessionHandoff allocates a destination and its display number
// in one transaction. Dead or pending destinations retain their assigned number.
func (s *SQLiteStore) ReserveNewAgentSessionHandoff(ctx context.Context, workspaceID, sourceID, targetID, requestID string) (string, error) {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	var id string
	err = tx.QueryRowContext(ctx, `
SELECT target_agent_session_id FROM agent_session_handoffs h
JOIN workspace_agent_sessions src ON src.workspace_id = h.workspace_id AND src.agent_session_id = h.source_agent_session_id AND src.deleted_at_unix_ms = 0
WHERE h.workspace_id = ? AND h.source_agent_session_id = ? AND h.target_agent_target_id = ? AND h.request_id = ?
`, workspaceID, sourceID, targetID, requestID).Scan(&id)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	id = uuid.NewString()
	result, err := tx.ExecContext(ctx, `
INSERT INTO agent_session_handoffs (workspace_id, source_agent_session_id, target_agent_target_id, target_agent_session_id, request_id)
SELECT workspace_id, agent_session_id, ?, ?, ? FROM workspace_agent_sessions
WHERE workspace_id = ? AND agent_session_id = ? AND deleted_at_unix_ms = 0
`, targetID, id, requestID, workspaceID, sourceID)
	if err != nil {
		return "", err
	}
	inserted, err := result.RowsAffected()
	if err != nil || inserted == 0 {
		return "", err
	}
	_, err = tx.ExecContext(ctx, handoffConnectedSessions+`
, previous AS (
  SELECT COALESCE(MAX(o.ordinal), 0) AS last
  FROM paired p JOIN agent_session_handoff_ordinals o
    ON o.workspace_id = ? AND o.session_id = p.id AND o.target_id = ?
), unnumbered AS (
  SELECT p.id, s.created_at_unix_ms AS created
  FROM paired p JOIN workspace_agent_sessions s
    ON s.workspace_id = ? AND s.agent_session_id = p.id AND s.agent_target_id = ? AND s.deleted_at_unix_ms = 0
  WHERE NOT EXISTS (
    SELECT 1 FROM agent_session_handoff_ordinals o WHERE o.workspace_id = s.workspace_id AND o.session_id = p.id
  )
  UNION ALL SELECT ?, 9223372036854775807
)
INSERT INTO agent_session_handoff_ordinals (workspace_id, session_id, target_id, ordinal)
SELECT ?, u.id, ?, previous.last + ROW_NUMBER() OVER (ORDER BY u.created, u.id)
FROM unnumbered u CROSS JOIN previous
`, sourceID, workspaceID, workspaceID, targetID, workspaceID, targetID, id, workspaceID, targetID)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return id, nil
}

func (s *SQLiteStore) ListAgentSessionHandoffDestinations(ctx context.Context, workspaceID, sourceID string, includeSource bool) ([]workspacebiz.AgentHandoffDestination, error) {
	tx, err := s.readDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	groups, err := queryLiveAgentSessionHandoffGroupIDs(ctx, tx, workspaceID)
	if err != nil {
		return nil, err
	}
	destinations := []workspacebiz.AgentHandoffDestination{}
	group := groups[sourceID]
	if group == "" {
		return destinations, nil
	}
	var ids []string
	for id, other := range groups {
		if (includeSource || id != sourceID) && other == group {
			ids = append(ids, id)
		}
	}
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
SELECT s.agent_session_id, COALESCE(s.agent_target_id, ''), s.title, COALESCE(o.ordinal, 0),
       COALESCE((SELECT h.source_agent_session_id FROM agent_session_handoffs h
                 WHERE h.workspace_id = s.workspace_id AND h.target_agent_session_id = s.agent_session_id
                 LIMIT 1), '')
FROM workspace_agent_sessions s
LEFT JOIN agent_session_handoff_ordinals o ON o.workspace_id = s.workspace_id AND o.session_id = s.agent_session_id
WHERE s.workspace_id = ? AND s.agent_session_id IN (SELECT value FROM json_each(?))
ORDER BY s.agent_target_id, COALESCE(o.ordinal, 0), s.created_at_unix_ms, s.agent_session_id
`, workspaceID, string(idsJSON))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var dest workspacebiz.AgentHandoffDestination
		if err := rows.Scan(&dest.SessionID, &dest.TargetID, &dest.Title, &dest.Ordinal, &dest.SourceSessionID); err != nil {
			return nil, err
		}
		if groups[dest.SourceSessionID] != group {
			dest.SourceSessionID = ""
		}
		destinations = append(destinations, dest)
	}
	return destinations, rows.Err()
}

func (s *SQLiteStore) ListAgentSessionHandoffOrdinals(ctx context.Context, workspaceID string, sessionIDs []string) (map[string]int, error) {
	idsJSON, err := json.Marshal(sessionIDs)
	if err != nil {
		return nil, err
	}
	rows, err := s.readDB.QueryContext(ctx, `
SELECT session_id, ordinal FROM agent_session_handoff_ordinals
WHERE workspace_id = ? AND session_id IN (SELECT value FROM json_each(?))
`, workspaceID, string(idsJSON))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]int, len(sessionIDs))
	for rows.Next() {
		var id string
		var ordinal int
		if err := rows.Scan(&id, &ordinal); err != nil {
			return nil, err
		}
		result[id] = ordinal
	}
	return result, rows.Err()
}
