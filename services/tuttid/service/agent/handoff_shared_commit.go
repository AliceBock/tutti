package agent

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	agenthost "github.com/tutti-os/tutti/packages/agent/host"
	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

type HandoffSharingStore interface {
	GetSession(context.Context, string, string) (agentstore.Session, bool, error)
	GetHandoffShared(context.Context, string, string) (handoffsharing.Snapshot, error)
	SaveHandoffSharedCommit(context.Context, string, string, handoffsharing.CommitRecord, int) (handoffsharing.Snapshot, error)
	GetHandoffSharedContext(context.Context, string, string, string) (handoffsharing.Snapshot, error)
	ResolveHandoffSharedContext(context.Context, string, string, handoffsharing.ContextReference) (handoffsharing.Snapshot, error)
}

type HandoffSharing struct {
	Store HandoffSharingStore
}

func (s HandoffSharing) ReadContext(ctx context.Context, workspaceID, sourceID, targetID string) (handoffsharing.Snapshot, error) {
	return s.Store.GetHandoffSharedContext(ctx, workspaceID, sourceID, targetID)
}

func (s HandoffSharing) ResolveContext(ctx context.Context, workspaceID, sessionID string, ref handoffsharing.ContextReference) (*agenthost.PromptContentBlock, error) {
	if s.Store == nil {
		return nil, fmt.Errorf("handoff shared context store is unavailable")
	}
	snapshot, err := s.Store.ResolveHandoffSharedContext(ctx, workspaceID, sessionID, ref)
	if err != nil || (snapshot.Commit == nil && snapshot.Materials == nil) {
		return nil, err
	}
	source := &agenthost.PromptContentSource{Kind: handoffsharing.ContextSourceKind, ID: snapshot.ID}
	var parts []string
	if record := snapshot.Commit; record != nil {
		source.Revision = record.Revision
		text := fmt.Sprintf("Group shared Git commit\nRepository: %s\nBranch: %s\nCommit SHA: %s",
			record.Repository, record.Branch, record.SHA)
		if record.FileChanges != "" {
			text += "\n" + record.FileChanges
		}
		if record.Note != "" {
			text += "\nNote: " + record.Note
		}
		parts = append(parts, text)
	}
	if m := snapshot.Materials; m != nil {
		source.Components = map[string]int{"materials": m.Revision, "epoch": m.Epoch}
		parts = append(parts, snapshot.MaterialText())
	}
	return &agenthost.PromptContentBlock{Type: "text", Text: strings.Join(parts, "\n\n"), Source: source}, nil
}

func (s HandoffSharing) Read(ctx context.Context, workspaceID, sessionID string) (handoffsharing.Snapshot, error) {
	return s.Store.GetHandoffShared(ctx, workspaceID, sessionID)
}

var handoffCommitSHA = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

func (s HandoffSharing) PreviewCommit(ctx context.Context, workspaceID, sessionID string) (handoffsharing.Commit, error) {
	if _, err := s.Read(ctx, workspaceID, sessionID); err != nil {
		return handoffsharing.Commit{}, err
	}
	session, found, err := s.Store.GetSession(ctx, workspaceID, sessionID)
	if err != nil {
		return handoffsharing.Commit{}, err
	}
	if !found {
		return handoffsharing.Commit{}, handoffsharing.ErrGroupNotFound
	}
	if strings.TrimSpace(session.Cwd) == "" {
		return handoffsharing.Commit{}, handoffsharing.ErrCommitUnavailable
	}

	ctx, cancel := context.WithTimeout(ctx, gitBranchListTimeout)
	defer cancel()
	commonDir, err := runGit(ctx, session.Cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return handoffsharing.Commit{}, handoffsharing.ErrCommitUnavailable
	}
	root := filepath.Clean(strings.TrimSpace(commonDir))
	if filepath.Base(root) == ".git" {
		root = filepath.Dir(root)
	} else {
		checkoutRoot, err := runGit(ctx, session.Cwd, "rev-parse", "--show-toplevel")
		if err != nil {
			return handoffsharing.Commit{}, handoffsharing.ErrCommitUnavailable
		}
		root = filepath.Clean(strings.TrimSpace(checkoutRoot))
	}
	status, err := runGit(ctx, session.Cwd, "--no-optional-locks", "-c", "core.fsmonitor=false",
		"status", "--porcelain=v2", "-z", "--branch", "--no-ahead-behind", "--untracked-files=no", "--no-renames", "--ignore-submodules=dirty")
	if err != nil {
		return handoffsharing.Commit{}, handoffsharing.ErrCommitUnavailable
	}
	commit := handoffsharing.Commit{Repository: filepath.Base(root)}
	entries := strings.Split(status, "\x00")
	for _, line := range entries {
		if value, ok := strings.CutPrefix(line, "# branch.oid "); ok {
			commit.SHA = strings.TrimSpace(value)
		}
		if value, ok := strings.CutPrefix(line, "# branch.head "); ok {
			commit.Branch = strings.TrimSpace(value)
		}
	}
	if !handoffCommitSHA.MatchString(commit.SHA) || commit.Branch == "" {
		return handoffsharing.Commit{}, handoffsharing.ErrCommitUnavailable
	}
	commit.FileChanges = handoffFileChanges(ctx, session.Cwd, commit.SHA, entries)
	return commit, nil
}

func (s HandoffSharing) RecordCommit(ctx context.Context, workspaceID, sessionID string, expected handoffsharing.Commit, note string, revision int) (handoffsharing.Snapshot, error) {
	current, err := s.PreviewCommit(ctx, workspaceID, sessionID)
	if err != nil {
		return handoffsharing.Snapshot{}, err
	}
	if current != expected {
		return handoffsharing.Snapshot{}, fmt.Errorf("%w: Git changed after preview", handoffsharing.ErrConflict)
	}
	return s.Store.SaveHandoffSharedCommit(ctx, workspaceID, sessionID, handoffsharing.CommitRecord{
		Commit: current, Note: strings.TrimSpace(note), SourceSessionID: sessionID,
	}, revision)
}
