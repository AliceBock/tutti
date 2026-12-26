package agentcontext

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
	agentservice "github.com/tutti-os/tutti/services/tuttid/service/agent"
	cliservice "github.com/tutti-os/tutti/services/tuttid/service/cli"
	"github.com/tutti-os/tutti/services/tuttid/service/cli/framework"
)

type HandoffMaterialsStore interface {
	GetHandoffMaterialIndex(context.Context, string, string) (handoffsharing.MaterialIndex, error)
	GetHandoffMaterials(context.Context, string, string) (handoffsharing.Materials, error)
	AppendAgentMaterial(context.Context, string, string, string, int, handoffsharing.Material) (handoffsharing.Materials, error)
}

func (p Provider) WithHandoffMaterials(store HandoffMaterialsStore) Provider {
	p.handoffMaterials = store
	return p
}

type handoffReadInput struct {
	ID string `cli:"id" description:"Read one listed material including its text."`
}

type handoffPublishInput struct {
	Kind     string `cli:"kind" validate:"required" enum:"artifact,task" description:"artifact for results or evidence, task for proposals or open questions."`
	Title    string `cli:"title" validate:"required"`
	Text     string `cli:"text" validate:"required"`
	Evidence string `cli:"evidence" validate:"required" description:"Version, verification or source supporting the entry."`
}

func (p Provider) newHandoffMaterialsCommand() cliservice.Command {
	return framework.Register(framework.CommandSpec[handoffReadInput]{
		ID:          appID + ".agent.handoff-materials",
		Path:        []string{"agent", "handoff-materials"},
		Summary:     "Read current Handoff group materials",
		Description: "List titles, member activity, shared Git and current tracked changes. Supply --id for one body.",
		Kind:        framework.KindGet,
		Workspace:   framework.WorkspaceRequired,
		Inputs:      framework.FromStruct[handoffReadInput](),
		Output: framework.OutputSpec{DefaultMode: cliservice.OutputModeJSON, DefaultView: framework.ViewDetail, JSON: true,
			JSONViews: map[framework.OutputView]func(any) map[string]any{framework.ViewDetail: handoffJSON}},
		Run: p.runHandoffMaterials,
	})
}

func (p Provider) newHandoffPublishCommand() cliservice.Command {
	return framework.Register(framework.CommandSpec[handoffPublishInput]{
		ID:          appID + ".agent.handoff-publish",
		Path:        []string{"agent", "handoff-publish"},
		Summary:     "Append a result or proposal to the current Handoff group",
		Description: "Publish a result with evidence or a proposed task. Only users maintain confirmed decisions.",
		Kind:        framework.KindAction,
		Workspace:   framework.WorkspaceRequired,
		Inputs:      framework.FromStruct[handoffPublishInput](),
		Output: framework.OutputSpec{DefaultMode: cliservice.OutputModeJSON, DefaultView: framework.ViewSummary, JSON: true,
			JSONViews: map[framework.OutputView]func(any) map[string]any{framework.ViewSummary: handoffJSON}},
		Run: p.runHandoffPublish,
	})
}

func handoffJSON(result any) map[string]any {
	return result.(map[string]any)
}

func (p Provider) currentHandoff(ctx context.Context, invoke framework.InvokeContext, list bool, allowed ...string) (handoffsharing.MaterialIndex, error) {
	for key := range invoke.Request.Input {
		if !slices.Contains(allowed, key) {
			return handoffsharing.MaterialIndex{}, cliservice.InvalidInputKeyError(key)
		}
	}
	if p.handoffMaterials == nil {
		return handoffsharing.MaterialIndex{}, cliservice.ServiceUnavailableError("Handoff materials unavailable", nil)
	}
	session := strings.TrimSpace(invoke.Request.Context.AgentSessionID)
	if strings.TrimSpace(invoke.Request.Context.WorkspaceID) == "" || session == "" {
		return handoffsharing.MaterialIndex{}, cliservice.InvalidInputReasonError("handoff_session_required", "Run inside a Handoff group session", nil)
	}
	var state handoffsharing.MaterialIndex
	var err error
	if list {
		state, err = p.handoffMaterials.GetHandoffMaterialIndex(ctx, invoke.WorkspaceID, session)
	} else {
		state.Materials, err = p.handoffMaterials.GetHandoffMaterials(ctx, invoke.WorkspaceID, session)
	}
	if err != nil {
		return handoffsharing.MaterialIndex{}, cliservice.WorkspaceOperationError("Cannot read current Handoff group", err)
	}
	return state, nil
}

func handoffEntry(item handoffsharing.Material) map[string]any {
	return map[string]any{"id": item.ID, "title": item.Title, "kind": item.Kind, "sourceSessionId": item.SourceSessionID, "revision": item.Revision, "agentAuthored": item.AgentAuthored}
}

func (p Provider) runHandoffMaterials(ctx context.Context, invoke framework.InvokeContext, input handoffReadInput) (any, error) {
	state, err := p.currentHandoff(ctx, invoke, input.ID == "", "id")
	if err != nil {
		return nil, err
	}
	index := make([]any, 0, len(state.Items))
	for _, item := range state.Items {
		if input.ID == "" {
			index = append(index, handoffEntry(item))
			continue
		}
		if item.ID == input.ID {
			entry := handoffEntry(item)
			entry["text"] = item.Text
			return entry, nil
		}
	}
	if input.ID != "" {
		return nil, cliservice.InvalidInputReasonError("handoff_material_not_found", "No such material in the current Handoff group", nil)
	}
	result := map[string]any{"revision": state.Revision, "items": index, "members": state.Members}
	if state.MembersTruncated {
		result["membersTruncated"] = true
	}
	if shared := state.Commit; shared != nil {
		result["sharedGit"] = map[string]any{
			"sourceSessionId": shared.SourceSessionID, "revision": shared.Revision, "updatedAtUnixMs": shared.UpdatedAtUnixMS,
			"repository": shared.Repository, "branch": shared.Branch, "sha": shared.SHA,
		}
	}
	current, changed, gitErr := agentservice.HandoffWorkingTree(ctx, state.CallerCwd)
	git := map[string]any{"sourceSessionId": strings.TrimSpace(invoke.Request.Context.AgentSessionID), "available": gitErr == nil}
	if gitErr == nil {
		git["repository"] = current.Repository
		git["branch"] = current.Branch
		git["sha"] = current.SHA
		git["trackedChanges"] = changed
	}
	result["currentGit"] = git
	return result, nil
}

func (p Provider) runHandoffPublish(ctx context.Context, invoke framework.InvokeContext, input handoffPublishInput) (any, error) {
	if mode := invoke.Request.OutputMode; mode != "" && mode != cliservice.OutputModeJSON {
		return nil, cliservice.InvalidInputReasonError("handoff_json_required", "Use --json for Handoff publication", nil)
	}
	state, err := p.currentHandoff(ctx, invoke, false, "kind", "title", "text", "evidence")
	if err != nil {
		return nil, err
	}
	item := handoffsharing.Material{Kind: input.Kind, Title: input.Title, Text: input.Text + "\n\nEvidence: " + input.Evidence, AgentAuthored: true}
	saved, err := p.handoffMaterials.AppendAgentMaterial(ctx, invoke.WorkspaceID, strings.TrimSpace(invoke.Request.Context.AgentSessionID), state.GroupID, state.Revision, item)
	if errors.Is(err, handoffsharing.ErrInvalidMaterials) {
		return nil, cliservice.InvalidInputReasonError("invalid_handoff_materials", "Check material size or group capacity", err)
	}
	if err != nil {
		return nil, cliservice.WorkspaceOperationError("Cannot append Handoff material", err)
	}
	if len(saved.Items) != len(state.Items)+1 {
		return nil, cliservice.WorkspaceOperationError("Unexpected Handoff publication result", nil)
	}
	return handoffEntry(saved.Items[len(state.Items)]), nil
}
