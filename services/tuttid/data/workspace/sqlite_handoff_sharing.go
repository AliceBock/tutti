package workspace

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

func (s *SQLiteStore) applyAgentHandoffSharing(ctx context.Context) error {
	_, err := s.writeDB.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS agent_handoff_shared_members (
  workspace_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  shared_id TEXT NOT NULL,
  PRIMARY KEY (workspace_id, session_id)
);
CREATE INDEX IF NOT EXISTS idx_agent_handoff_shared_members ON agent_handoff_shared_members (workspace_id, shared_id);
CREATE TABLE IF NOT EXISTS agent_handoff_shared_commits (
  workspace_id TEXT NOT NULL,
  shared_id TEXT NOT NULL,
  repository TEXT NOT NULL,
  branch TEXT NOT NULL,
  sha TEXT NOT NULL,
  note TEXT NOT NULL,
  source_session_id TEXT NOT NULL,
  updated_at_unix_ms INTEGER NOT NULL,
  revision INTEGER NOT NULL,
  PRIMARY KEY (workspace_id, shared_id)
);
CREATE TABLE IF NOT EXISTS agent_handoff_materials (
  workspace_id TEXT NOT NULL,
  shared_id TEXT NOT NULL,
  revision INTEGER NOT NULL,
  epoch INTEGER NOT NULL,
  items BLOB NOT NULL,
  PRIMARY KEY (workspace_id, shared_id)
);
-- The destination receives ownership with its canonical session row. Pending
-- reservations never become members, and a deleted source cannot grant it.
CREATE TRIGGER IF NOT EXISTS trg_agent_handoff_share_on_destination_insert
AFTER INSERT ON workspace_agent_sessions
WHEN NEW.deleted_at_unix_ms = 0
BEGIN
  INSERT INTO agent_handoff_shared_members (workspace_id, session_id, shared_id)
  SELECT NEW.workspace_id, NEW.agent_session_id, MIN(m.shared_id)
  FROM agent_session_handoffs h
  JOIN workspace_agent_sessions src
    ON src.workspace_id = h.workspace_id AND src.agent_session_id = h.source_agent_session_id
   AND src.deleted_at_unix_ms = 0
  JOIN agent_handoff_shared_members m
    ON m.workspace_id = src.workspace_id AND m.session_id = src.agent_session_id
  WHERE h.workspace_id = NEW.workspace_id AND h.target_agent_session_id = NEW.agent_session_id
    AND h.target_agent_target_id = NEW.agent_target_id
  HAVING COUNT(DISTINCT m.shared_id) = 1
  ON CONFLICT (workspace_id, session_id) DO NOTHING;
END;
`)
	return err
}

func (s *SQLiteStore) GetHandoffShared(ctx context.Context, workspaceID, sessionID string) (handoffsharing.Snapshot, error) {
	tx, err := s.readDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	defer func() { _ = tx.Rollback() }()
	id, _, _, err := resolveHandoffSharedScope(ctx, tx, workspaceID, sessionID)
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	return readHandoffShared(ctx, tx, workspaceID, id)
}

func (s *SQLiteStore) GetHandoffSharedContext(ctx context.Context, workspaceID, sourceID, targetID string) (handoffsharing.Snapshot, error) {
	return s.readHandoffContext(ctx, workspaceID, sourceID, targetID, nil)
}

func (s *SQLiteStore) ResolveHandoffSharedContext(ctx context.Context, workspaceID, targetID string, ref handoffsharing.ContextReference) (handoffsharing.Snapshot, error) {
	return s.readHandoffContext(ctx, workspaceID, targetID, targetID, &ref)
}

// Resolve membership, the current record, and delivery against the same read snapshot.
func (s *SQLiteStore) readHandoffContext(ctx context.Context, workspaceID, sourceID, targetID string, ref *handoffsharing.ContextReference) (handoffsharing.Snapshot, error) {
	tx, err := s.readDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	defer func() { _ = tx.Rollback() }()
	id, _, members, err := resolveHandoffSharedScope(ctx, tx, workspaceID, sourceID)
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	if !slices.Contains(members, targetID) {
		return handoffsharing.Snapshot{}, handoffsharing.ErrGroupNotFound
	}
	snapshot, err := readHandoffShared(ctx, tx, workspaceID, id)
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	if ref != nil {
		if snapshot.Commit == nil || snapshot.ID != ref.SharedID || snapshot.Commit.Revision != ref.Revision {
			return handoffsharing.Snapshot{}, handoffsharing.ErrConflict
		}
		if ref.Manual {
			return snapshot, nil
		}
	}
	if snapshot.Commit == nil {
		return snapshot, nil
	}
	var delivered bool
	err = tx.QueryRowContext(ctx, `
SELECT EXISTS (
  SELECT 1 FROM workspace_agent_turn_submissions AS submission
  JOIN workspace_agent_turn_history AS history
    USING (workspace_id, agent_session_id, turn_id)
  JOIN workspace_agent_turns AS turn USING (workspace_id, agent_session_id, turn_id)
  JOIN json_each(submission.content_json) AS block
  WHERE submission.workspace_id = ? AND submission.agent_session_id = ?
    AND history.history_state = 'effective'
    AND length(trim(coalesce(turn.root_provider_turn_id, ''))) > 0
    AND block.type = 'object'
    AND json_extract(block.value, '$.source.kind') = ?
    AND json_extract(block.value, '$.source.id') = ?
    AND json_extract(block.value, '$.source.revision') = ?
)`, workspaceID, targetID, handoffsharing.ContextSourceKind, snapshot.ID, snapshot.Commit.Revision).Scan(&delivered)
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	if delivered {
		return handoffsharing.Snapshot{ID: snapshot.ID, Delivered: true}, nil
	}
	return snapshot, nil
}

func (s *SQLiteStore) SaveHandoffSharedCommit(ctx context.Context, workspaceID, sessionID string, record handoffsharing.CommitRecord, revision int) (handoffsharing.Snapshot, error) {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	defer func() { _ = tx.Rollback() }()
	id, _, members, err := resolveHandoffSharedScope(ctx, tx, workspaceID, sessionID)
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	current, err := readHandoffShared(ctx, tx, workspaceID, id)
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	currentRevision := 0
	if current.Commit != nil {
		currentRevision = current.Commit.Revision
	}
	if revision != currentRevision {
		return handoffsharing.Snapshot{}, handoffsharing.ErrConflict
	}
	if id == "" {
		id = uuid.NewString()
	}
	for _, member := range members {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO agent_handoff_shared_members (workspace_id, session_id, shared_id) VALUES (?, ?, ?)
ON CONFLICT (workspace_id, session_id) DO NOTHING`, workspaceID, member, id); err != nil {
			return handoffsharing.Snapshot{}, err
		}
	}
	record.Revision = currentRevision + 1
	record.SourceSessionID = sessionID
	record.UpdatedAtUnixMS = time.Now().UnixMilli()
	if _, err := tx.ExecContext(ctx, `
INSERT INTO agent_handoff_shared_commits
  (workspace_id, shared_id, repository, branch, sha, note, source_session_id, updated_at_unix_ms, revision)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (workspace_id, shared_id) DO UPDATE SET
  repository = excluded.repository, branch = excluded.branch, sha = excluded.sha,
  note = excluded.note, source_session_id = excluded.source_session_id,
  updated_at_unix_ms = excluded.updated_at_unix_ms, revision = excluded.revision
`, workspaceID, id, record.Repository, record.Branch, record.SHA, record.Note, record.SourceSessionID, record.UpdatedAtUnixMS, record.Revision); err != nil {
		return handoffsharing.Snapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return handoffsharing.Snapshot{}, err
	}
	return handoffsharing.Snapshot{ID: id, Commit: &record}, nil
}

func readHandoffShared(ctx context.Context, tx *sql.Tx, workspaceID, id string) (handoffsharing.Snapshot, error) {
	snapshot := handoffsharing.Snapshot{ID: id}
	if id == "" {
		return snapshot, nil
	}
	record := new(handoffsharing.CommitRecord)
	err := tx.QueryRowContext(ctx, `
SELECT repository, branch, sha, note, source_session_id, updated_at_unix_ms, revision
FROM agent_handoff_shared_commits WHERE workspace_id = ? AND shared_id = ?
`, workspaceID, id).Scan(&record.Repository, &record.Branch, &record.SHA, &record.Note, &record.SourceSessionID, &record.UpdatedAtUnixMS, &record.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return snapshot, nil
	}
	if err != nil {
		return snapshot, err
	}
	snapshot.Commit = record
	return snapshot, nil
}

// Only live group membership grants access. A record pinned to two live
// components remains conflicted until its ownership can be resolved.
func resolveHandoffSharedScope(ctx context.Context, tx *sql.Tx, workspaceID, sessionID string) (string, string, []string, error) {
	liveGroups, err := queryLiveAgentSessionHandoffGroupIDs(ctx, tx, workspaceID)
	if err != nil {
		return "", "", nil, err
	}
	group := liveGroups[sessionID]
	if group == "" {
		return "", "", nil, handoffsharing.ErrGroupNotFound
	}
	var members []string
	for id, root := range liveGroups {
		if root == group {
			members = append(members, id)
		}
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT session_id, shared_id FROM agent_handoff_shared_members WHERE workspace_id = ?", workspaceID)
	if err != nil {
		return "", "", nil, err
	}
	defer rows.Close()
	var sharingID string
	otherGroups := make(map[string]bool)
	for rows.Next() {
		var id, candidate string
		if err := rows.Scan(&id, &candidate); err != nil {
			return "", "", nil, err
		}
		switch root := liveGroups[id]; {
		case root == group:
			if sharingID != "" && sharingID != candidate {
				return "", "", nil, handoffsharing.ErrConflict
			}
			sharingID = candidate
		case root != "":
			otherGroups[candidate] = true
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", nil, err
	}
	if otherGroups[sharingID] {
		return "", "", nil, handoffsharing.ErrConflict
	}
	return sharingID, group, members, nil
}
