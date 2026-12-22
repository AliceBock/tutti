package agenthost

import (
	"context"
	"fmt"
	"strings"

	storesqlite "github.com/tutti-os/tutti/packages/agent/store-sqlite"
)

func (h *Host) validateDelegation(ctx context.Context, workspace string, child *ChildDelegation) error {
	parent, found, err := h.store.GetSession(ctx, workspace, child.ParentSessionID)
	if err != nil {
		return err
	}
	if !found || parent.Kind != storesqlite.SessionKindRoot || parent.ActiveTurnID != child.ParentTurnID {
		return fmt.Errorf("%w: delegation requires the original active root turn", ErrInvalidArgument)
	}
	return nil
}

func (child *ChildDelegation) matches(settings *ComposerSettings) bool {
	if settings == nil {
		return child.Model == "" && child.ReasoningEffort == ""
	}
	return (child.Model == "" || child.Model == strings.TrimSpace(settings.Model)) && (child.ReasoningEffort == "" || child.ReasoningEffort == strings.TrimSpace(settings.ReasoningEffort))
}

// A native child shares its parent's provider. Managed children have their
// own controllers. Keep one durable cancellation with exact target ids, and
// route provider I/O independently before confirming the whole operation.
func (h *Host) cancelRuntimeTree(ctx context.Context, input RuntimeCancelInput) (RuntimeCancelResult, error) {
	native := input
	native.Targets = nil
	var managed []RuntimeCancelTarget
	for _, t := range input.Targets {
		if t.AgentSessionID != input.RootAgentSessionID {
			s, found, err := h.store.GetSession(ctx, input.WorkspaceID, t.AgentSessionID)
			if err != nil {
				return RuntimeCancelResult{}, err
			}
			if found && s.IsManagedChild() {
				managed = append(managed, t)
				continue
			}
		}
		native.Targets = append(native.Targets, t)
	}
	if len(managed) == 0 {
		return h.runtime.Cancel(ctx, input)
	}
	if len(native.Targets) == 0 && len(managed) == 1 {
		input.RootAgentSessionID = managed[0].AgentSessionID
		return h.runtime.Cancel(ctx, input)
	}
	var confirmed []RuntimeCancelTarget
	uncertain := false
	for _, target := range managed {
		one := input
		one.RootAgentSessionID = target.AgentSessionID
		one.Targets = []RuntimeCancelTarget{target}
		result, err := h.runtime.Cancel(ctx, one)
		if err != nil || result.ProviderStateLost || result.TargetAbsent {
			settled, readErr := h.cancelRuntimeOperationTargetsSettled(ctx, input.WorkspaceID, one.Targets)
			if readErr != nil || !settled {
				uncertain = true
			}
			continue
		}
		confirmed = append(confirmed, result.ConfirmedTargets...)
	}
	result, err := h.runtime.Cancel(ctx, native)
	if uncertain {
		return RuntimeCancelResult{}, ErrRuntimeCancelDeliveryUnconfirmed
	}
	result.ConfirmedTargets = append(result.ConfirmedTargets, confirmed...)
	return result, err
}
