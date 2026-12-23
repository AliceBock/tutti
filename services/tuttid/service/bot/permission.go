package bot

import (
	"github.com/tutti-os/tutti/packages/agent/daemon/providerregistry"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
)

type SourceAuthority struct {
	ProjectDirectory string
	FullAccess       bool
}

func permissionRank(permission string) int {
	switch permission {
	case providerregistry.BotReadOnly:
		return 1
	case providerregistry.BotWorkspaceWrite:
		return 2
	case providerregistry.BotFullAccess:
		return 3
	default:
		return 0
	}
}

func resolveCallPermission(input bot.CallInput, ceiling string, source SourceAuthority, policy providerregistry.BotRuntimePolicy) (permission, cwd string, err error) {
	permission = input.Permission
	switch {
	case input.AllowWrite && (permission == "" || permission == providerregistry.BotWorkspaceWrite):
		permission = providerregistry.BotWorkspaceWrite
	case input.AllowWrite:
		return "", "", bot.Reject("bot_permission_conflict", "request contains conflicting Bot permissions")
	case permission == "":
		permission = providerregistry.BotReadOnly
	}
	if permissionRank(permission) == 0 || permissionRank(permission) > permissionRank(ceiling) {
		return "", "", bot.Reject("bot_permission_ceiling", "the requested permission exceeds this Bot's ceiling")
	}
	if policy.Mode(permission) == "" {
		if permission == providerregistry.BotReadOnly && policy.Mode(providerregistry.BotFullAccess) != "" {
			return "", "", bot.ErrFullAccessConfirmation
		}
		return "", "", bot.Reject("bot_permission_unsupported", "the selected Agent cannot enforce the requested Bot permission")
	}
	switch permission {
	case providerregistry.BotWorkspaceWrite:
		if source.ProjectDirectory == "" {
			return "", "", bot.Reject("bot_source_project_write_required", "the source session must allow writes in a project outside plan mode")
		}
		cwd = source.ProjectDirectory
	case providerregistry.BotFullAccess:
		if input.SourceSessionID != "" && !source.FullAccess {
			return "", "", bot.Reject("bot_source_full_access_required", "the source Agent session must allow Full Access outside plan mode")
		}
	}
	return permission, cwd, nil
}

func canUseCachedWebSearch(provider, permission string) bool {
	return providerregistry.BotPolicy(provider).SupportsCachedWebSearch && permission == providerregistry.BotFullAccess
}
