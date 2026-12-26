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
	tx, err := s.readDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return handoffsharing.Materials{}, err
	}
	defer tx.Rollback()
	id, group, _, err := resolveHandoffSharedScope(ctx, tx, workspaceID, sessionID)
	if err != nil {
		return handoffsharing.Materials{}, err
	}
	result, err := readHandoffMaterials(ctx, tx, workspaceID, id)
	result.GroupID = group
	return result, err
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
