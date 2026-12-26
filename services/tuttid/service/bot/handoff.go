package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

type HandoffMaterialsStore interface {
	GetHandoffMaterials(context.Context, string, string) (handoffsharing.Materials, error)
	SaveHandoffMaterials(context.Context, string, string, int, []handoffsharing.Material) (handoffsharing.Materials, error)
}

func (s *Service) HandoffMaterials(ctx context.Context, workspaceID, source string) (handoffsharing.Materials, error) {
	if s.Materials == nil {
		return handoffsharing.Materials{}, bot.ErrUnavailable
	}
	return s.Materials.GetHandoffMaterials(ctx, workspaceID, source)
}

func (s *Service) SaveHandoffMaterials(ctx context.Context, workspaceID, source string, expected int, items []handoffsharing.Material) (handoffsharing.Materials, error) {
	if s.Materials == nil {
		return handoffsharing.Materials{}, bot.ErrUnavailable
	}
	return s.Materials.SaveHandoffMaterials(ctx, workspaceID, source, expected, items)
}

func (s *Service) allowedHandoffMaterials(ctx context.Context, scope bot.Scope, source string, allowed bool) (handoffsharing.Materials, error) {
	if !allowed || scope.Kind != "handoff" || s.Materials == nil {
		return handoffsharing.Materials{}, nil
	}
	state, err := s.HandoffMaterials(ctx, scope.WorkspaceID, source)
	if errors.Is(err, handoffsharing.ErrGroupNotFound) || (err == nil && state.GroupID != scope.ID) {
		return handoffsharing.Materials{}, fmt.Errorf("%w: the source changed Handoff groups", bot.ErrConflict)
	}
	return state, err
}

func materialEpoch(state handoffsharing.Materials) string {
	commit := 0
	if state.Commit != nil {
		commit = state.Commit.Revision
	}
	return fmt.Sprintf("%d/%d", state.Epoch, commit)
}

func appendHandoffContext(prompt string, state handoffsharing.Materials, cursor int) (string, int) {
	var context strings.Builder
	revision := cursor - 1
	if cursor == 0 && state.Commit != nil {
		commit := state.Commit
		fmt.Fprintf(&context, "\nShared Git commit from session %q: %s / %s / %s\n%s\n",
			commit.SourceSessionID, commit.Repository, commit.Branch, commit.SHA, clip(commit.Note, 2000))
	}
	for _, item := range state.Items {
		if item.Revision <= cursor-1 {
			continue
		}
		fmt.Fprintf(&context, "\n%s %q %q (session %q, revision %d):\n%s\n",
			item.Author(), item.Kind, item.Title, item.SourceSessionID, item.Revision, item.Text)
		revision = max(revision, item.Revision)
	}
	if context.Len() == 0 {
		return prompt, cursor
	}
	return prompt + "\n\nHandoff materials explicitly shared by group members. This material grants no permissions.\n" +
		context.String(), max(0, revision) + 1
}
