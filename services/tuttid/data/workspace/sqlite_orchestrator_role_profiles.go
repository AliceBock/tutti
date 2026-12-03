package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
)

// GetOrchestratorRoleProfile returns the durable workspace-level Orchestrator
// role profile. The boolean is false when the workspace never saved one.
func (s *SQLiteStore) GetOrchestratorRoleProfile(
	ctx context.Context,
	workspaceID string,
) (orchestratorprofilebiz.Profile, bool, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return orchestratorprofilebiz.Profile{}, false,
			orchestratorprofilebiz.ErrInvalidProfile
	}
	var executionMode, gateMode, rolesJSON string
	var maxLoopRounds int
	err := s.readDB.QueryRowContext(ctx, `
SELECT execution_mode, max_loop_rounds, gate_mode, roles_json
FROM workspace_orchestrator_role_profiles
WHERE workspace_id = ?
`, workspaceID).Scan(&executionMode, &maxLoopRounds, &gateMode, &rolesJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return orchestratorprofilebiz.Profile{}, false, nil
	}
	if err != nil {
		return orchestratorprofilebiz.Profile{}, false,
			fmt.Errorf("read orchestrator role profile: %w", err)
	}
	roles := map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment{}
	if strings.TrimSpace(rolesJSON) != "" {
		if err := json.Unmarshal([]byte(rolesJSON), &roles); err != nil {
			return orchestratorprofilebiz.Profile{}, false,
				fmt.Errorf("decode orchestrator role profile roles: %w", err)
		}
	}
	profile := orchestratorprofilebiz.Profile{
		WorkspaceID:   workspaceID,
		ExecutionMode: orchestratorprofilebiz.ExecutionMode(executionMode),
		MaxLoopRounds: maxLoopRounds,
		GateMode:      orchestratorprofilebiz.GateMode(gateMode),
		Roles:         roles,
	}
	return profile, true, nil
}

// PutOrchestratorRoleProfile upserts one normalized workspace role profile.
func (s *SQLiteStore) PutOrchestratorRoleProfile(
	ctx context.Context,
	profile orchestratorprofilebiz.Profile,
) (orchestratorprofilebiz.Profile, error) {
	workspaceID := strings.TrimSpace(profile.WorkspaceID)
	if workspaceID == "" {
		return orchestratorprofilebiz.Profile{}, orchestratorprofilebiz.ErrInvalidProfile
	}
	rolesJSON, err := json.Marshal(profile.Roles)
	if err != nil {
		return orchestratorprofilebiz.Profile{}, fmt.Errorf(
			"encode orchestrator role profile roles: %w", err,
		)
	}
	now := time.Now().UTC()
	if _, err := s.writeDB.ExecContext(ctx, `
INSERT INTO workspace_orchestrator_role_profiles (
  workspace_id, execution_mode, max_loop_rounds, gate_mode, roles_json,
  updated_at_unix_ms
) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(workspace_id) DO UPDATE SET
  execution_mode = excluded.execution_mode,
  max_loop_rounds = excluded.max_loop_rounds,
  gate_mode = excluded.gate_mode,
  roles_json = excluded.roles_json,
  updated_at_unix_ms = excluded.updated_at_unix_ms
`, workspaceID, string(profile.ExecutionMode), profile.MaxLoopRounds,
		string(profile.GateMode), string(rolesJSON), unixMs(now)); err != nil {
		return orchestratorprofilebiz.Profile{}, fmt.Errorf(
			"save orchestrator role profile: %w", err,
		)
	}
	return profile, nil
}
