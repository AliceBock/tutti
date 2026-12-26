package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

func (s *SQLiteStore) GetHandoffMaterials(ctx context.Context, workspaceID, sessionID string) (handoffsharing.Materials, error) {
	index, err := s.readHandoffIndex(ctx, workspaceID, sessionID, false)
	return index.Materials, err
}

func (s *SQLiteStore) GetHandoffMaterialIndex(ctx context.Context, workspaceID, sessionID string) (handoffsharing.MaterialIndex, error) {
	return s.readHandoffIndex(ctx, workspaceID, sessionID, true)
}

func (s *SQLiteStore) readHandoffIndex(ctx context.Context, workspaceID, sessionID string, includeActivity bool) (handoffsharing.MaterialIndex, error) {
	var index handoffsharing.MaterialIndex
	tx, err := s.readDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return index, err
	}
	defer tx.Rollback()
	id, group, members, err := resolveHandoffSharedScope(ctx, tx, workspaceID, sessionID)
	if err != nil {
		return index, err
	}
	index.Materials, err = readHandoffMaterials(ctx, tx, workspaceID, id)
	index.GroupID = group
	if err != nil || !includeActivity {
		return index, err
	}
	// A deleted bridge can split a group between reads. Use the same snapshot
	// for membership, material versions and visible turns.
	err = readHandoffActivity(ctx, tx, workspaceID, sessionID, members, &index)
	return index, err
}

func readHandoffActivity(ctx context.Context, tx *sql.Tx, workspaceID, sessionID string, members []string, index *handoffsharing.MaterialIndex) error {
	const limit = 12
	ids, err := json.Marshal(members)
	if err != nil {
		return err
	}
	// Match ListLatestTurns' effective-history order without loading turn
	// contents or probing providers. Active and latest are distinct.
	rows, err := tx.QueryContext(ctx, `
SELECT s.agent_session_id, COALESCE(s.agent_target_id,''), CASE WHEN s.agent_session_id=? THEN COALESCE(s.cwd,'') ELSE '' END,
       COALESCE(active.phase,''), COALESCE(latest.phase,''), COALESCE(latest.outcome,''), COALESCE(latest.updated_at_unix_ms,0)
FROM workspace_agent_sessions s
LEFT JOIN workspace_agent_turns active
  ON active.workspace_id=s.workspace_id AND active.agent_session_id=s.agent_session_id AND active.turn_id=s.active_turn_id
LEFT JOIN workspace_agent_turns latest
  ON latest.workspace_id=s.workspace_id AND latest.agent_session_id=s.agent_session_id AND latest.turn_id=(
    SELECT t.turn_id FROM workspace_agent_turns t
    WHERE t.workspace_id=s.workspace_id AND t.agent_session_id=s.agent_session_id
      AND NOT EXISTS (
        SELECT 1 FROM workspace_agent_turn_history h
        WHERE h.workspace_id=t.workspace_id AND h.agent_session_id=t.agent_session_id
          AND h.turn_id=t.turn_id AND h.history_state='retracted'
      )
    ORDER BY t.updated_at_unix_ms DESC, t.created_at_unix_ms DESC, t.started_at_unix_ms DESC, t.turn_id DESC
    LIMIT 1
  )
WHERE s.workspace_id=? AND s.agent_session_id IN (SELECT value FROM json_each(?)) AND s.deleted_at_unix_ms=0
ORDER BY s.agent_session_id=? DESC, s.active_turn_id IS NOT NULL DESC, s.updated_at_unix_ms DESC, s.agent_session_id
LIMIT ?`, sessionID, workspaceID, string(ids), sessionID, limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var member handoffsharing.MemberActivity
		var cwd string
		if err := rows.Scan(&member.SessionID, &member.AgentTargetID, &cwd, &member.ActiveTurnPhase, &member.LatestTurnPhase, &member.LatestTurnOutcome, &member.LatestTurnUpdatedAtUnixMS); err != nil {
			return err
		}
		if member.SessionID == sessionID {
			index.CallerCwd = cwd
		}
		index.Members = append(index.Members, member)
	}
	index.MembersTruncated = len(members) > len(index.Members)
	return rows.Err()
}

func (s *SQLiteStore) SaveHandoffMaterials(ctx context.Context, workspaceID, sessionID string, expected int, input []handoffsharing.Material) (handoffsharing.Materials, error) {
	return s.writeHandoffMaterials(ctx, workspaceID, sessionID, expected, "", input)
}

// AppendAgentMaterial accepts one contribution, never a client copy of the group's
// decisions. Verify membership and read the previous items in the write transaction.
func (s *SQLiteStore) AppendAgentMaterial(ctx context.Context, workspaceID, sessionID, expectedGroup string, expected int, item handoffsharing.Material) (handoffsharing.Materials, error) {
	if expectedGroup == "" || item.ID != "" || (item.Kind != "artifact" && item.Kind != "task") {
		return handoffsharing.Materials{}, handoffsharing.ErrInvalidMaterials
	}
	item.AgentAuthored = true
	return s.writeHandoffMaterials(ctx, workspaceID, sessionID, expected, expectedGroup, []handoffsharing.Material{item})
}

func (s *SQLiteStore) writeHandoffMaterials(ctx context.Context, workspaceID, sessionID string, expected int, expectedGroup string, input []handoffsharing.Material) (handoffsharing.Materials, error) {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return handoffsharing.Materials{}, err
	}
	defer tx.Rollback()

	id, group, members, err := resolveHandoffSharedScope(ctx, tx, workspaceID, sessionID)
	if err != nil {
		return handoffsharing.Materials{}, err
	}
	previous, err := readHandoffMaterials(ctx, tx, workspaceID, id)
	if err != nil {
		return handoffsharing.Materials{}, err
	}
	if previous.Revision != expected || (expectedGroup != "" && group != expectedGroup) {
		return handoffsharing.Materials{}, handoffsharing.ErrConflict
	}
	if expectedGroup != "" {
		input = append(previous.Items, input...)
	}
	items, err := handoffsharing.NormalizeMaterials(input)
	if err != nil {
		return handoffsharing.Materials{}, err
	}
	if id == "" {
		id = uuid.NewString()
	}
	for _, member := range members {
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_handoff_shared_members (workspace_id,session_id,shared_id)
			VALUES(?,?,?) ON CONFLICT (workspace_id,session_id) DO NOTHING`, workspaceID, member, id); err != nil {
			return handoffsharing.Materials{}, err
		}
	}
	next := handoffsharing.Materials{ID: id, GroupID: group, Revision: expected + 1, Epoch: previous.Epoch, Items: items, Commit: previous.Commit}
	if err := reviseMaterials(&next, previous, sessionID); err != nil {
		return handoffsharing.Materials{}, err
	}
	data, err := json.Marshal(next.Items)
	if err != nil {
		return handoffsharing.Materials{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO agent_handoff_materials(workspace_id,shared_id,revision,epoch,items)
		VALUES(?,?,?,?,?) ON CONFLICT (workspace_id,shared_id) DO UPDATE
		SET revision=excluded.revision,epoch=excluded.epoch,items=excluded.items`,
		workspaceID, id, next.Revision, next.Epoch, data); err != nil {
		return handoffsharing.Materials{}, err
	}
	return next, tx.Commit()
}

func reviseMaterials(next *handoffsharing.Materials, previous handoffsharing.Materials, sessionID string) error {
	remaining := make(map[string]handoffsharing.Material, len(previous.Items))
	for _, item := range previous.Items {
		remaining[item.ID] = item
	}
	destructive := false
	for i, item := range next.Items {
		if item.ID == "" {
			item.ID = uuid.NewString()
		} else {
			old, found := remaining[item.ID]
			if !found {
				return handoffsharing.ErrConflict
			}
			delete(remaining, item.ID)
			if old.Kind == item.Kind && old.Title == item.Title && old.Text == item.Text {
				next.Items[i] = old
				continue
			}
			destructive = true
		}
		item.Revision, item.SourceSessionID = next.Revision, sessionID
		next.Items[i] = item
	}
	if destructive || len(remaining) != 0 {
		next.Epoch++
	}
	return nil
}

func readHandoffMaterials(ctx context.Context, tx *sql.Tx, workspaceID, id string) (handoffsharing.Materials, error) {
	result := handoffsharing.Materials{ID: id, Items: []handoffsharing.Material{}}
	if id == "" {
		return result, nil
	}
	shared, err := readHandoffShared(ctx, tx, workspaceID, id)
	if err != nil {
		return result, err
	}
	result.Commit = shared.Commit
	var raw []byte
	err = tx.QueryRowContext(ctx, `SELECT revision,epoch,items FROM agent_handoff_materials
		WHERE workspace_id=? AND shared_id=?`, workspaceID, id).Scan(&result.Revision, &result.Epoch, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if err := json.Unmarshal(raw, &result.Items); err != nil {
		return result, err
	}
	return result, nil
}
