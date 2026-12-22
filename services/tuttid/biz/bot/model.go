// Package bot defines local Bot records. Scope and runtime session identities
// are daemon-owned and excluded from the transport projection.
package bot

import (
	"errors"
	"time"
)

var (
	ErrInvalid     = errors.New("invalid Bot operation")
	ErrMissing     = errors.New("Bot or requested record was not found")
	ErrConflict    = errors.New("Bot or requested record changed")
	ErrUnavailable = errors.New("Bot service is unavailable")
)

type Definition struct {
	ID                  string          `json:"id"`
	Revision            int             `json:"revision"`
	Name                string          `json:"name"`
	Avatar              string          `json:"avatar,omitempty"`
	Role                string          `json:"role,omitempty"`
	AgentTargetID       string          `json:"agentTargetId"`
	Model               string          `json:"model,omitempty"`
	ReasoningEffort     string          `json:"reasoningEffort,omitempty"`
	Instructions        string          `json:"instructions,omitempty"`
	Permission          string          `json:"permission"`
	AllowReferences     bool            `json:"allowReferences"`
	PersonalAgentFile   string          `json:"personalAgentFile,omitempty"`
	PersonalAgentConfig string          `json:"personalAgentConfig,omitempty"`
	ApprovedSkills      []string        `json:"approvedSkills,omitempty"`
	ImportedSkills      []ImportedSkill `json:"-"`
	HermesMemory        bool            `json:"hermesMemory,omitempty"`
}

type ImportedSkill struct {
	ID    string
	Title string
	Text  string
}

type Scope struct {
	WorkspaceID string
	Kind        string
	ID          string
}

type Reference struct {
	SessionID string `json:"sessionId,omitempty"`
	MessageID string `json:"messageId"`
}

type CallInput struct {
	ID              string      `json:"id"`
	Prompt          string      `json:"prompt"`
	SourceSessionID string      `json:"sourceSessionId,omitempty"`
	References      []Reference `json:"references,omitempty"`
	Continuation    string      `json:"continuation,omitempty"`
	AllowWrite      bool        `json:"allowWrite,omitempty"`
	Correction      bool        `json:"correction,omitempty"`
}

type Call struct {
	ID                 string    `json:"id"`
	BotID              string    `json:"botId"`
	BotName            string    `json:"botName"`
	SourceSessionID    string    `json:"sourceSessionId,omitempty"`
	Prompt             string    `json:"prompt"`
	Status             string    `json:"status"`
	Result             string    `json:"result,omitempty"`
	Error              string    `json:"error,omitempty"`
	ContinuationStatus string    `json:"continuationStatus,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
}

type CallRecord struct {
	Call
	Input             CallInput
	Scope             Scope
	Revision          int
	TargetSessionID   string
	TargetTurnID      string
	MaterialEpoch     string
	MaterialCursor    int
	ProjectionPending bool
}

type Experience struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Source  string   `json:"source"`
	State   string   `json:"state"`
	Support []string `json:"support"`
	Against []string `json:"against"`
}

type ExperienceRecord struct {
	Experience
	Scope Scope
}

type Trigger struct {
	ID              string     `json:"id"`
	Kind            string     `json:"kind"`
	Enabled         bool       `json:"enabled"`
	EveryMinutes    int        `json:"everyMinutes,omitempty"`
	SourceSessionID string     `json:"sourceSessionId,omitempty"`
	Prompt          string     `json:"prompt"`
	NextAt          *time.Time `json:"nextAt,omitempty"`
}

type TriggerRecord struct {
	Trigger
	WorkspaceID string
}

type State struct {
	ContextEpoch    int
	MaterialCursors map[string]int
	Definition      Definition
	ImportedFiles   map[string]string
	Sessions        map[string]string
	Calls           []CallRecord
	Experiences     []ExperienceRecord
	Triggers        []TriggerRecord
}
