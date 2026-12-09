package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	agentactivitybiz "github.com/tutti-os/tutti/packages/agent/store-sqlite"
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
ON CONFLICT (workspace_id, source_agent_session_id, target_agent_target_id, request_id) DO UPDATE SET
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

func (s *SQLiteStore) HasAgentSessionHandoffReservation(ctx context.Context, workspaceID, agentSessionID, agentTargetID string) (bool, error) {
	var reserved bool
	err := s.writeDB.QueryRowContext(ctx, `
SELECT EXISTS (
  SELECT 1 FROM agent_session_handoffs
  WHERE workspace_id = ? AND target_agent_session_id = ? AND target_agent_target_id = ?
)
`, workspaceID, agentSessionID, agentTargetID).Scan(&reserved)
	return reserved, err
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
	groups, err := s.liveAgentSessionHandoffGroupIDs(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for _, id := range sessionIDs {
		if groupID, ok := groups[id]; ok {
			result[id] = groupID
		}
	}
	return result, nil
}

// ListAgentSessionHandoffMessageTimes reads the latest conversation message in
// each requested session. Opening, renaming or running tools cannot move it.
func (s *SQLiteStore) ListAgentSessionHandoffMessageTimes(ctx context.Context, workspaceID string, sessionIDs []string) (map[string]int64, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	ids, err := json.Marshal(sessionIDs)
	if err != nil {
		return nil, err
	}
	rows, err := s.writeDB.QueryContext(ctx, `
SELECT agent_session_id, MAX(COALESCE(NULLIF(occurred_at_unix_ms, 0), created_at_unix_ms))
FROM workspace_agent_messages
WHERE workspace_id = ?
  AND agent_session_id IN (SELECT CAST(value AS TEXT) FROM json_each(?))
  AND deleted_at_unix_ms = 0
  AND kind = 'text'
  AND role IN ('user', 'assistant', 'agent')
GROUP BY agent_session_id
`, workspaceID, string(ids))
	if err != nil {
		return nil, fmt.Errorf("list handoff session message times: %w", err)
	}
	defer rows.Close()
	times := make(map[string]int64, len(sessionIDs))
	for rows.Next() {
		var id string
		var timestamp int64
		if err := rows.Scan(&id, &timestamp); err != nil {
			return nil, fmt.Errorf("scan handoff session message time: %w", err)
		}
		times[id] = timestamp
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate handoff session message times: %w", err)
	}
	return times, nil
}

func (s *SQLiteStore) liveAgentSessionHandoffGroupIDs(ctx context.Context, workspaceID string) (map[string]string, error) {
	return queryLiveAgentSessionHandoffGroupIDs(ctx, s.writeDB, workspaceID)
}

func queryLiveAgentSessionHandoffGroupIDs(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, workspaceID string) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `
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
	result := make(map[string]string, len(parent))
	for id := range parent {
		result[id] = find(id)
	}
	return result, nil
}

// Hydrate all visible same-section members of the groups introduced by the
// page. Pagination still advances across the original ordered session rows.
func (s *SQLiteStore) appendRailHandoffMembers(
	ctx context.Context,
	workspaceID, agentTargetID string,
	pages []agentactivitybiz.SessionSectionPage,
) error {
	groups, err := s.liveAgentSessionHandoffGroupIDs(ctx, workspaceID)
	if err != nil || len(groups) == 0 {
		return err
	}
	loaded := make(map[string]bool)
	wantedGroups := make(map[string]bool)
	groupsBySection := make(map[string]map[string]bool)
	var sections []string
	for _, page := range pages {
		sectionGroups := make(map[string]bool)
		for _, session := range page.Sessions {
			loaded[session.ID] = true
			if groupID := groups[session.ID]; groupID != "" {
				sectionGroups[groupID] = true
				wantedGroups[groupID] = true
			}
		}
		if len(sectionGroups) > 0 {
			groupsBySection[page.SectionKey] = sectionGroups
			sections = append(sections, page.SectionKey)
		}
	}
	var missing []string
	for sessionID, groupID := range groups {
		if wantedGroups[groupID] && !loaded[sessionID] {
			missing = append(missing, sessionID)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	// Reuse the section reader's visibility, pin, project and target filters.
	members, ok, err := s.agentReadStore().ListSessionSections(ctx, agentactivitybiz.ListSessionSectionsInput{
		WorkspaceID: workspaceID, AgentTargetID: agentTargetID, SectionKeys: sections,
		IncludedSessionIDs: missing, LimitPerSection: len(missing),
	})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("read rail handoff members: invalid section scope")
	}
	bySection := make(map[string][]agentactivitybiz.Session, len(members.Sections))
	for _, page := range members.Sections {
		for _, session := range page.Sessions {
			if groupsBySection[page.SectionKey][groups[session.ID]] {
				bySection[page.SectionKey] = append(bySection[page.SectionKey], session)
			}
		}
	}
	for index, page := range pages {
		pages[index].Sessions = append(page.Sessions, bySection[page.SectionKey]...)
	}
	return nil
}
