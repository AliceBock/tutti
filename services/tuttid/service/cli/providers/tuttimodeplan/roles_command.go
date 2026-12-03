package tuttimodeplan

import (
	"context"

	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
	cliservice "github.com/tutti-os/tutti/services/tuttid/service/cli"
	"github.com/tutti-os/tutti/services/tuttid/service/cli/framework"
)

type OrchestratorRoles interface {
	Get(context.Context, string) (orchestratorprofilebiz.Profile, error)
}

func (p Provider) WithOrchestratorRoles(roles OrchestratorRoles) Provider {
	p.roles = roles
	return p
}

type rolesInput struct{}

type roleBinding struct {
	Role orchestratorprofilebiz.Role `json:"role"`
	orchestratorprofilebiz.Assignment
}

func (p Provider) newRolesCommand() cliservice.Command {
	return framework.Register(framework.CommandSpec[rolesInput]{
		ID:          appID + ".plan.roles",
		Path:        []string{"plan", "roles"},
		Summary:     "Get the workspace Orchestrator role profile",
		Description: "Read saved role bindings and loop settings to use as constraints when planning.",
		Kind:        framework.KindGet,
		Visibility:  cliservice.CapabilityVisibilityPublic,
		Workspace:   framework.WorkspaceRequired,
		Workspaces:  p.workspaces,
		Inputs:      framework.FromStruct[rolesInput](),
		Output:      planJSONOutput(framework.ViewDetail),
		Run:         p.runRoles,
	})
}

func (p Provider) runRoles(ctx context.Context, invoke framework.InvokeContext, _ rolesInput) (any, error) {
	if p.roles == nil {
		return nil, cliservice.ServiceUnavailableError("Tutti Mode orchestrator role profile is unavailable", nil)
	}
	profile, err := p.roles.Get(ctx, invoke.WorkspaceID)
	if err != nil {
		return nil, cliservice.ServiceUnavailableError("Read Tutti Mode orchestrator role profile", err)
	}
	bindings := make([]roleBinding, 0, len(profile.Roles))
	for _, role := range orchestratorprofilebiz.Roles() {
		if assignment := profile.Roles[role]; assignment.Assigned() {
			bindings = append(bindings, roleBinding{Role: role, Assignment: assignment})
		}
	}
	return map[string]any{
		"workspaceId":   invoke.WorkspaceID,
		"executionMode": profile.ExecutionMode,
		"maxLoopRounds": profile.EffectiveMaxLoopRounds(),
		"gateMode":      profile.GateMode,
		"roles":         bindings,
	}, nil
}
