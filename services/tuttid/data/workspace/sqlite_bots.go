package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
)

// The Bot catalog stores daemon-owned state separately from canonical Agent
// activity and existing workspace preferences.
func (s *SQLiteStore) applyBotsV1(ctx context.Context) error {
	_, err := s.writeDB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS local_bots (
			id TEXT PRIMARY KEY,
			state BLOB NOT NULL
		)`)
	return err
}

func (s *SQLiteStore) ListBotStates(ctx context.Context) ([]bot.State, error) {
	rows, err := s.writeDB.QueryContext(ctx, "SELECT state FROM local_bots ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := make([]bot.State, 0)
	for rows.Next() {
		state, err := readBotState(rows)
		if err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	return states, rows.Err()
}

func (s *SQLiteStore) ReadBotState(ctx context.Context, id string) (bot.State, error) {
	return readBotState(s.writeDB.QueryRowContext(ctx, "SELECT state FROM local_bots WHERE id = ?", id))
}

func (s *SQLiteStore) MutateBotState(ctx context.Context, id string, mutate func(*bot.State) error) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	state, err := readBotState(tx.QueryRowContext(ctx, "SELECT state FROM local_bots WHERE id = ?", id))
	if err != nil && !errors.Is(err, bot.ErrMissing) {
		return err
	}
	if err := mutate(&state); err != nil {
		return err
	}
	if state.Definition.ID == "" {
		_, err = tx.ExecContext(ctx, "DELETE FROM local_bots WHERE id = ?", id)
	} else {
		data, encodeErr := json.Marshal(state)
		if encodeErr != nil {
			return encodeErr
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO local_bots (id, state) VALUES (?, ?)
			ON CONFLICT (id) DO UPDATE SET state = excluded.state`, id, data)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func readBotState(row interface{ Scan(...any) error }) (bot.State, error) {
	var payload []byte
	if err := row.Scan(&payload); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return bot.State{}, bot.ErrMissing
		}
		return bot.State{}, err
	}
	var state bot.State
	if err := json.Unmarshal(payload, &state); err != nil {
		return bot.State{}, fmt.Errorf("decode local Bot state: %w", err)
	}
	return state, nil
}
