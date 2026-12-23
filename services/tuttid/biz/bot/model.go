// Package bot defines local Bot records. Scope and runtime session identities
// are daemon-owned and excluded from the transport projection.
package bot

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalid                = errors.New("invalid Bot operation")
	ErrMissing                = errors.New("Bot or requested record was not found")
	ErrConflict               = errors.New("Bot or requested record changed")
	ErrUnavailable            = errors.New("Bot service is unavailable")
	ErrFullAccessConfirmation = Reject("bot_full_access_confirmation_required", "select Full Access explicitly in a client that supports it")
)

// Rejection exposes a stable product reason. Detail is for daemon diagnostics.
type Rejection struct {
	Reason string
	Detail string
}

func (r Rejection) Error() string { return ErrInvalid.Error() + ": " + r.Detail }
func (r Rejection) Unwrap() error { return ErrInvalid }

func Reject(reason, detail string) error {
	return Rejection{Reason: reason, Detail: detail}
}

func IsRuntimeSessionID(id string) bool {
	return strings.HasPrefix(strings.TrimSpace(id), "bot-")
}

type Definition struct {
	ID                   string            `json:"id"`
	Revision             int               `json:"revision"`
	Name                 string            `json:"name"`
	Avatar               string            `json:"avatar,omitempty"`
	Role                 string            `json:"role,omitempty"`
	AgentTargetID        string            `json:"agentTargetId"`
	Model                string            `json:"model,omitempty"`
	ReasoningEffort      string            `json:"reasoningEffort,omitempty"`
	Speed                string            `json:"speed,omitempty"`
	Instructions         string            `json:"instructions,omitempty"`
	Permission           string            `json:"permission"`
	AllowReferences      bool              `json:"allowReferences"`
	AllowSharedMaterials *bool             `json:"allowSharedMaterials,omitempty"`
	WebSearch            bool              `json:"webSearch,omitempty"`
	SkillFiles           map[string]string `json:"-"`
	PersonalAgentFile    string            `json:"personalAgentFile,omitempty"`
	PersonalAgentConfig  string            `json:"personalAgentConfig,omitempty"`
	ApprovedSkills       []string          `json:"approvedSkills,omitempty"`
	ImportedSkills       []ImportedSkill   `json:"-"`
	HermesMemory         bool              `json:"hermesMemory,omitempty"`
}

// CanReadSharedMaterials keeps the former combined setting for stored definitions
// from before those two authorities were independently configurable.
func (d Definition) CanReadSharedMaterials() bool {
	if d.AllowSharedMaterials != nil {
		return *d.AllowSharedMaterials
	}
	return d.AllowReferences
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
	Permission      string      `json:"permission,omitempty"`
	Correction      bool        `json:"correction,omitempty"`
}

type Call struct {
	ID                 string    `json:"id"`
	BotID              string    `json:"botId"`
	BotName            string    `json:"botName"`
	SourceSessionID    string    `json:"sourceSessionId,omitempty"`
	Prompt             string    `json:"prompt"`
	Permission         string    `json:"permission,omitempty"`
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
	ContextEpoch      int
	TargetSessionID   string
	TargetTurnID      string
	WorkingDirectory  string
	RuntimeKey        string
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
	ID               string     `json:"id"`
	Kind             string     `json:"kind"`
	Enabled          bool       `json:"enabled"`
	AllowFullAccess  bool       `json:"allowFullAccess,omitempty"`
	SuspensionReason string     `json:"suspensionReason,omitempty"`
	EveryMinutes     int        `json:"everyMinutes,omitempty"`
	SourceSessionID  string     `json:"sourceSessionId,omitempty"`
	Prompt           string     `json:"prompt"`
	NextAt           *time.Time `json:"nextAt,omitempty"`
}

type TriggerRecord struct {
	Trigger
	WorkspaceID        string
	AuthorizedRevision int
}

type State struct {
	ContextEpoch    int
	MaterialCursors map[string]int
	Definition      Definition
	ImportedFiles   map[string]string
	SkillFiles      map[string]string `json:"skillFiles,omitempty"`
	Sessions        map[string]string
	Calls           []CallRecord
	Experiences     []ExperienceRecord
	Triggers        []TriggerRecord
}
