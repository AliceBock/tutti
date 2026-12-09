package agent

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

type HandoffSharingStore interface {
	GetSession(context.Context, string, string) (agentstore.Session, bool, error)
	GetHandoffShared(context.Context, string, string) (handoffsharing.Snapshot, error)
	SaveHandoffSharedCommit(context.Context, string, string, handoffsharing.CommitRecord, int) (handoffsharing.Snapshot, error)
}

type HandoffSharing struct {
	Store HandoffSharingStore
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
	status, err := runGit(ctx, session.Cwd, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "--untracked-files=no")
	if err != nil {
		return handoffsharing.Commit{}, handoffsharing.ErrCommitUnavailable
	}
	commit := handoffsharing.Commit{Repository: filepath.Base(root)}
	for _, line := range strings.Split(status, "\n") {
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
