package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/tutti-os/tutti/packages/agent/daemon/providerregistry"
	"github.com/tutti-os/tutti/packages/agent/store-sqlite/canonical"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
)

type botSessionContextKey struct{}

type botSessionAdmission struct {
	workspaceID string
	sessionID   string
}

// WithBotSession admits only the exact private session selected by the Bot
// service after checking the incoming call's scope and permission.
func WithBotSession(ctx context.Context, workspaceID, id string) context.Context {
	return context.WithValue(ctx, botSessionContextKey{}, botSessionAdmission{workspaceID, id})
}

func requireBotSessionAdmission(ctx context.Context, workspaceID, id string) error {
	admitted, _ := ctx.Value(botSessionContextKey{}).(botSessionAdmission)
	if bot.IsRuntimeSessionID(id) && (admitted.sessionID != strings.TrimSpace(id) || admitted.workspaceID != strings.TrimSpace(workspaceID)) {
		return ErrSessionNotFound
	}
	return nil
}

func requireBotRuntimePolicy(provider, mode string, runtimeContext map[string]any) error {
	strategy, _ := runtimeContext[canonical.BotMemoryIsolationRuntimeContextKey].(string)
	authority, _ := runtimeContext[canonical.FixedToolAuthorityRuntimeContextKey].(string)
	if authority == "auto" {
		authority = providerregistry.BotWorkspaceWrite
	}
	policy := providerregistry.BotPolicy(provider)
	if strategy == "" || strategy != policy.MemoryIsolation || mode == "" || mode != policy.Mode(authority) {
		return fmt.Errorf("%w: the Bot runtime's discussion memory or permission policy changed", ErrInvalidArgument)
	}
	return nil
}

// BotExtensionPermissionDeclared checks the installed extension profile
// without starting the user's ordinary Agent or a live model catalog probe.
func (s *Service) BotExtensionPermissionDeclared(ctx context.Context, ref map[string]any, provider, mode string) bool {
	profile, err := s.extensionComposerProfileForLaunch(ctx, ref)
	if err != nil {
		return false
	}
	projection, err := projectExtensionPermissionConfig(extensionPermissionProjectionInput{
		Profile: profile, Provider: provider,
	})
	if err != nil {
		return false
	}
	for _, candidate := range projection.Config.Modes {
		if candidate.ID == mode && candidate.Semantic == PermissionModeSemanticFullAccess {
			return true
		}
	}
	return false
}

// Existing Bot sessions already used the restricted Codex home or bare
// Claude configuration. Restore their history with the current launch guard.
func upgradeLegacyBotRuntimeContext(session *PersistedSession) {
	if session.InternalRuntimeContext[canonical.BotMemoryIsolationRuntimeContextKey] != nil {
		return
	}
	authority, _ := session.InternalRuntimeContext[canonical.FixedToolAuthorityRuntimeContextKey].(string)
	if !((session.Provider == providerregistry.CodexProviderID && (authority == "read-only" || authority == "auto")) ||
		(session.Provider == providerregistry.ClaudeCodeProviderID && authority == "read-only")) {
		return
	}
	session.InternalRuntimeContext[canonical.BotMemoryIsolationRuntimeContextKey] = providerregistry.BotPolicy(session.Provider).MemoryIsolation
}
