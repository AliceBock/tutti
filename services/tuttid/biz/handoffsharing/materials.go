package handoffsharing

import (
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidMaterials = errors.New("invalid Handoff materials")

type Material struct {
	AgentAuthored   bool   `json:"agentAuthored,omitempty"`
	ID              string `json:"id"`
	Kind            string `json:"kind"`
	Title           string `json:"title"`
	Text            string `json:"text"`
	SourceSessionID string `json:"sourceSessionId"`
	Revision        int    `json:"revision"`
}

type Materials struct {
	GroupID  string
	ID       string
	Revision int
	Epoch    int
	Items    []Material
	Commit   *CommitRecord
}

// MaterialIndex is a read-only projection. Activity never advances material
// revisions or delivery cursors. Only the caller's checkout can be inspected.
type MaterialIndex struct {
	Materials
	CallerCwd        string `json:"-"`
	Members          []MemberActivity
	MembersTruncated bool
}

type MemberActivity struct {
	SessionID                 string `json:"sessionId"`
	AgentTargetID             string `json:"agentTargetId"`
	ActiveTurnPhase           string `json:"activeTurnPhase,omitempty"`
	LatestTurnPhase           string `json:"latestTurnPhase,omitempty"`
	LatestTurnOutcome         string `json:"latestTurnOutcome,omitempty"`
	LatestTurnUpdatedAtUnixMS int64  `json:"latestTurnUpdatedAtUnixMs,omitempty"`
}

func NormalizeMaterials(items []Material) ([]Material, error) {
	if len(items) > 16 {
		return nil, ErrInvalidMaterials
	}
	result := make([]Material, 0, len(items))
	total := 0
	for _, item := range items {
		item.Title, item.Text = strings.TrimSpace(item.Title), strings.TrimSpace(item.Text)
		total += len(item.Title) + len(item.Text)
		if item.Title == "" || len(item.Title) > 200 || item.Text == "" || len(item.Text) > 4000 || total > 20000 {
			return nil, ErrInvalidMaterials
		}
		if item.AgentAuthored && item.Kind == "decision" {
			return nil, ErrInvalidMaterials
		}
		switch item.Kind {
		case "artifact", "decision", "task":
		default:
			return nil, ErrInvalidMaterials
		}
		result = append(result, item)
	}
	return result, nil
}

func (m Material) Author() string {
	if m.AgentAuthored {
		return "agent"
	}
	return "user"
}

// MaterialText is shared by the recipient preview and the trusted prompt resolver.
// Keep exact decisions. Long reports are discoverable by ID instead of being replayed.
func (s Snapshot) MaterialText() string {
	m := s.Materials
	if m == nil {
		return ""
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Handoff materials v%d. Reference only, no new permissions.", m.Revision)
	if s.ResetMaterials {
		out.WriteString(" Replace previous group materials with this list.")
	}
	for _, item := range m.Items {
		author := item.Author()
		fmt.Fprintf(&out, "\n%s %s %q (session %q, v%d, id %s)", author, item.Kind, item.Title, item.SourceSessionID, item.Revision, item.ID)
		if item.Kind != "decision" && len([]rune(item.Text)) > 320 {
			out.WriteString(" [read via agent handoff-materials --id]")
		} else {
			fmt.Fprintf(&out, ": %q", item.Text)
		}
	}
	return out.String()
}
