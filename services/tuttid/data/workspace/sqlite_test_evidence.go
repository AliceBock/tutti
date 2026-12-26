package workspace

import (
	"context"

	"github.com/tutti-os/tutti/services/tuttid/biz/testevidence"
)

func (s *SQLiteStore) applyTestEvidence(ctx context.Context) error {
	_, err := s.writeDB.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS agent_test_evidence (
 workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 project TEXT NOT NULL,
 case_id TEXT NOT NULL,
 inputs TEXT NOT NULL,
 environment TEXT NOT NULL,
 result TEXT NOT NULL,
 evidence TEXT NOT NULL,
 source_session_id TEXT NOT NULL,
 head TEXT NOT NULL,
 recorded_at_unix_ms INTEGER NOT NULL,
 revision INTEGER NOT NULL,
 PRIMARY KEY (workspace_id, project, case_id)
);
CREATE INDEX IF NOT EXISTS idx_test_evidence_recent ON agent_test_evidence(workspace_id, project, recorded_at_unix_ms DESC);`)
	return err
}

func (s *SQLiteStore) ListTestEvidence(ctx context.Context, workspace, project, caseID string) ([]testevidence.Record, error) {
	query := `SELECT case_id, inputs, environment, result, evidence, source_session_id, head, recorded_at_unix_ms, revision
 FROM agent_test_evidence WHERE workspace_id=? AND project=?`
	args := []any{workspace, project}
	if caseID != "" {
		query += " AND case_id=?"
		args = append(args, caseID)
	}
	rows, err := s.readDB.QueryContext(ctx, query+" ORDER BY recorded_at_unix_ms DESC,case_id LIMIT 20", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []testevidence.Record
	for rows.Next() {
		var item testevidence.Record
		if err := rows.Scan(&item.CaseID, &item.Inputs, &item.Environment, &item.Result, &item.Evidence, &item.SourceSessionID, &item.Head, &item.RecordedAt, &item.Revision); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// A competing report that arrived after preflight must win, even when
// both sessions started with identical inputs and the first report failed.
func (s *SQLiteStore) SaveTestEvidence(ctx context.Context, workspace, project string, item testevidence.Record) (bool, error) {
	result, err := s.writeDB.ExecContext(ctx, `
 INSERT INTO agent_test_evidence (workspace_id, project, case_id, inputs, environment, result, evidence, source_session_id, head, recorded_at_unix_ms, revision)
 VALUES (?,?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT(workspace_id, project, case_id) DO UPDATE SET
 inputs=excluded.inputs, environment=excluded.environment, result=excluded.result,
 evidence=excluded.evidence, source_session_id=excluded.source_session_id,
 head=excluded.head, recorded_at_unix_ms=excluded.recorded_at_unix_ms, revision=excluded.revision
 WHERE agent_test_evidence.revision=excluded.revision-1`,
		workspace, project, item.CaseID, item.Inputs, item.Environment, item.Result, item.Evidence, item.SourceSessionID, item.Head, item.RecordedAt, item.Revision+1)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
