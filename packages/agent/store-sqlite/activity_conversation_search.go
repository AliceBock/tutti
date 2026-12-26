package storesqlite

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

type ConversationSearchInput struct {
	WorkspaceID      string
	SessionIDs       []string // nil means workspace, empty means nothing
	ProjectSessionID string   // resolve the caller’s canonical project in the message snapshot
	Query            string
	Author           string
	Since, Until     int64
}

// VisitConversationMessages streams candidates newest insertion first. The caller
// decides visible content and may stop at the first extra hit. Avoid sorting or
// collect the workspace's payloads, including large tool outputs.
func (s *Store) VisitConversationMessages(ctx context.Context, in ConversationSearchInput, visit func(Message, string) bool) error {
	if s == nil || s.db == nil || strings.TrimSpace(in.WorkspaceID) == "" || visit == nil {
		return errors.New("invalid conversation search")
	}
	if in.ProjectSessionID != "" && in.SessionIDs != nil {
		return errors.New("conflicting conversation scopes")
	}
	if in.SessionIDs != nil && len(in.SessionIDs) == 0 {
		return nil
	}
	filter, values, err := includedSessionIDsPredicate("m.agent_session_id", in.SessionIDs)
	if err != nil {
		return err
	}
	args := []any{in.WorkspaceID}
	args = append(args, values...)
	if in.ProjectSessionID != "" {
		// A worktree or nested cwd does not change canonical rail ownership.
		// Restrict the indexed message lookup before reading payloads.
		filter += ` AND m.agent_session_id IN (
   SELECT peer.agent_session_id FROM workspace_agent_sessions caller
   JOIN workspace_agent_sessions peer ON peer.workspace_id=caller.workspace_id
     AND peer.rail_section_key=caller.rail_section_key AND peer.rail_section_kind='project'
   WHERE caller.workspace_id=? AND caller.agent_session_id=? AND caller.deleted_at_unix_ms=0
     AND caller.rail_section_kind='project' AND trim(caller.rail_project_path)<>''
     AND json_extract(caller.session_metadata_json,'$.visible') IS NOT 0
 )`
		args = append(args, in.WorkspaceID, in.ProjectSessionID)
	}
	if in.Author != "" {
		filter += " AND m.role = ?"
		args = append(args, in.Author)
	}
	if in.Since > 0 {
		filter += " AND m.occurred_at_unix_ms >= ?"
		args = append(args, in.Since)
	}
	if in.Until > 0 {
		filter += " AND m.occurred_at_unix_ms < ?"
		args = append(args, in.Until)
	}
	// Blocks in the exact body are joined by newlines. A single line is a
	// necessary but insufficient match, even when the query spans blocks.
	needle, _, _ := strings.Cut(strings.ToLower(in.Query), "\n")
	fold := strings.ToUpper(needle) != needle
	escaped := func(r rune) bool { return unicode.IsControl(r) || r == '"' || r == '\\' || r == '/' }
	literal := strings.IndexFunc(needle, escaped) < 0
	// SQLite lower() is ASCII-only. An uncased literal (e.g. a Chinese phrase
	// or a number) can safely prune candidates before the turn joins. JSON
	// escapes may encode that literal, so those rows need decoded verification.
	for _, token := range strings.FieldsFunc(needle, func(r rune) bool {
		return escaped(r) || unicode.ToLower(r) != unicode.ToUpper(r)
	}) {
		if len(token) >= 3 {
			filter += ` AND (instr(m.payload_json,?)>0 OR instr(m.payload_json,'\u')>0)`
			args = append(args, token)
			break
		}
	}
	rows, err := s.db.QueryContext(ctx, `
 SELECT m.agent_session_id,m.message_id,m.version,m.turn_id,m.role,m.kind,m.status,
   COALESCE(m.semantics_json,''),m.payload_json,m.occurred_at_unix_ms,
   CASE WHEN m.role='assistant' THEN COALESCE(json_extract(NULLIF(t.completed_command_json,''),'$.finalAssistantMessageId'),'') ELSE '' END
 FROM workspace_agent_messages m
 CROSS JOIN workspace_agent_sessions s ON s.workspace_id=m.workspace_id AND s.agent_session_id=m.agent_session_id
 CROSS JOIN workspace_agent_turns t ON t.workspace_id=m.workspace_id AND t.agent_session_id=m.agent_session_id AND t.turn_id=m.turn_id
 WHERE m.workspace_id=? AND m.deleted_at_unix_ms=0 AND m.version>0 AND m.turn_id IS NOT NULL
   AND s.session_kind='root' AND s.deleted_at_unix_ms=0 AND json_extract(s.session_metadata_json,'$.visible') IS NOT 0
   AND ((m.role='user' AND m.kind='text') OR
        (m.role='assistant' AND m.status='completed'
          AND (m.kind='text' OR json_extract(NULLIF(m.semantics_json,''),'$.userVisibleAssistantResponse')=1)))
   AND (m.role='user' OR m.message_id=json_extract(NULLIF(t.completed_command_json,''),'$.finalAssistantMessageId'))
   AND NOT EXISTS (
     SELECT 1 FROM workspace_agent_turn_history h
     WHERE h.workspace_id=m.workspace_id AND h.agent_session_id=m.agent_session_id
       AND h.turn_id=m.turn_id AND h.history_state='retracted'
   ) `+filter+` ORDER BY m.id DESC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var message Message
		var semantics, body, final string
		if err := rows.Scan(&message.AgentSessionID, &message.MessageID, &message.Version, &message.TurnID,
			&message.Role, &message.Kind, &message.Status, &semantics, &body, &message.OccurredAtUnixMS, &final); err != nil {
			return err
		}
		// Skip JSON decoding on ordinary misses. Escaped characters may encode
		// any part of the literal, so always verify those on the decoded content.
		if needle != "" && literal && !strings.Contains(body, `\u`) {
			raw := body
			if fold {
				raw = strings.ToLower(raw)
			}
			if !strings.Contains(raw, needle) {
				continue
			}
		}
		if message.Kind != "text" && semantics != "" {
			if err := json.Unmarshal([]byte(semantics), &message.Semantics); err != nil {
				return err
			}
		}
		if err := json.Unmarshal([]byte(body), &message.Payload); err != nil {
			return err
		}
		if !visit(message, final) {
			break
		}
	}
	return rows.Err()
}
