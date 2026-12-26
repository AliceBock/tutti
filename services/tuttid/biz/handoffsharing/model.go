package handoffsharing

import "errors"

const ContextSourceKind = "handoff-shared-context"

var (
	ErrGroupNotFound     = errors.New("session does not belong to an active Handoff group")
	ErrConflict          = errors.New("shared handoff record changed or the group membership is ambiguous")
	ErrCommitUnavailable = errors.New("the session directory has no readable Git commit")
)

type Commit struct {
	FileChanges string
	Repository  string
	Branch      string
	SHA         string
}

type CommitRecord struct {
	Commit
	Note            string
	SourceSessionID string
	UpdatedAtUnixMS int64
	Revision        int
}

type Snapshot struct {
	Materials      *Materials
	ResetMaterials bool
	ID             string
	Commit         *CommitRecord
	Delivered      bool
}

type ContextReference struct {
	MaterialsRevision int
	SharedID          string
	Revision          int
	Manual            bool
}
