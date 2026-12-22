package bot

import (
	"context"
	"fmt"
	"strings"

	"github.com/tutti-os/tutti/packages/agent/daemon/providerregistry"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
	agent "github.com/tutti-os/tutti/services/tuttid/service/agent"
)

type TargetChoice struct {
	ID, Name, Provider          string
	WorkspaceWrite              bool
	RequiresExplicitCredentials bool
	ImportIDs                   []string
	UnavailableReason           string
}

func (a DaemonAgent) ListTargets(ctx context.Context, workspaceID string) ([]TargetChoice, error) {
	if _, err := a.Workspaces.Get(ctx, workspaceID); err != nil {
		return nil, bot.ErrMissing
	}
	targets, err := a.Targets.List(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]TargetChoice, 0, len(targets))
	harnesses := make(map[string]TargetChoice, len(targets))
	setupRequired := make(map[string]bool)
	for _, target := range targets {
		provider, reason := botHarnessAvailability(target)
		if reason == "" && a.Sessions != nil {
			missing, checked := setupRequired[provider]
			if !checked {
				missing = a.runtimeNeedsSetup(ctx, provider)
				setupRequired[provider] = missing
			}
			if missing {
				reason = "setup"
			}
		}
		item := TargetChoice{ID: target.ID, Name: target.Name, Provider: provider,
			WorkspaceWrite:              providerregistry.SupportsBotWorkspaceWrite(provider),
			RequiresExplicitCredentials: providerregistry.BotPolicy(provider).RequiresExplicitCredentials,
			ImportIDs:                   orcaImportIDs(target.ID, provider), UnavailableReason: reason}
		items = append(items, item)
		harnesses[item.ID] = item
	}
	if a.WorkspaceAgents == nil {
		return items, nil
	}
	agents, err := a.WorkspaceAgents.List(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	for _, named := range agents {
		harness, exists := harnesses[named.Harness.AgentTargetID]
		item := TargetChoice{ID: named.Agent.ID, Name: named.Agent.Name, Provider: harness.Provider,
			WorkspaceWrite: harness.WorkspaceWrite, UnavailableReason: harness.UnavailableReason,
			RequiresExplicitCredentials: harness.RequiresExplicitCredentials}
		if !exists {
			item.UnavailableReason = "workspace-agent"
		} else if item.UnavailableReason == "" {
			if _, err := a.WorkspaceAgents.Resolve(ctx, workspaceID, item.ID); err != nil {
				item.UnavailableReason = "workspace-agent"
			}
		}
		items = append(items, item)
	}
	return items, nil
}

func (a DaemonAgent) runtimeNeedsSetup(ctx context.Context, provider string) bool {
	statuses, err := a.Sessions.ListProviderAvailability(ctx, agent.ProviderAvailabilityInput{Provider: provider})
	if err != nil || len(statuses) != 1 {
		return false
	}
	// Native login status is independent of a workspace's Model Plan.
	for _, check := range statuses[0].Checks {
		if !check.Passed && (check.Name == "cli" || check.Name == "adapter" || check.Name == "support") {
			return true
		}
	}
	return false
}

func orcaImportIDs(id, provider string) []string {
	if !strings.HasPrefix(id, "local:") && !strings.HasPrefix(id, "extension:") {
		return nil
	}
	ids := []string{id, strings.TrimPrefix(strings.TrimPrefix(id, "local:"), "extension:")}
	if provider != "" && provider != ids[1] {
		ids = append(ids, provider)
	}
	if descriptor, ok := providerregistry.Find(provider); ok {
		ids = append(ids, descriptor.Identity.Aliases...)
	}
	return ids
}

func orcaRuntimeID(value string) (string, error) {
	agent := strings.ToLower(strings.TrimSpace(value))
	switch agent {
	case "hermes", "acp:hermes", "local:hermes", "extension:hermes":
		return "", hermesRuntimeError()
	case "":
		return "", fmt.Errorf("%w: the Orca Bot has no runtime. Choose an Agent explicitly", bot.ErrInvalid)
	}
	descriptor, ok := providerregistry.Find(strings.TrimPrefix(agent, "local:"))
	if ok && descriptor.Runtime.Bot.ReadOnlyMode != "" {
		return descriptor.Target.ID, nil
	}
	return "", fmt.Errorf("%w: Orca runtime %q cannot be selected automatically. Choose an available Bot runtime explicitly", bot.ErrInvalid, agent)
}
