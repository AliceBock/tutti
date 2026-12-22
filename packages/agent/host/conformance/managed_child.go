package conformance

import (
	"context"
	"fmt"

	agenthost "github.com/tutti-os/tutti/packages/agent/host"
)

// RunManagedChild checks a host-owned delegation below a running planning turn.
func RunManagedChild(ctx context.Context, host *agenthost.Host, input agenthost.CreateSessionInput) error {
	result, err := host.CreateSession(ctx, "ws", input)
	if err != nil {
		return err
	}
	child := result.Canonical
	if child.Kind != "child" || child.ParentAgentSessionID != "planner" || child.ParentTurnID != "plan-turn" || child.RootAgentSessionID != "planner" || child.RootTurnID != "plan-turn" || child.ParentToolCallID == "" || result.TurnID == "" {
		return fmt.Errorf("missing delegation identity: %#v", child)
	}
	messages, ok, err := host.ListSessionMessages(ctx, agenthost.SessionRef{WorkspaceID: "ws", AgentSessionID: "planner"}, agenthost.SessionMessageQuery{TurnID: "plan-turn", Limit: 10})
	if err != nil || !ok || len(messages.Messages) != 1 || messages.Messages[0].Payload["callId"] != child.ParentToolCallID || messages.Messages[0].Kind != "tool_call" {
		return fmt.Errorf("parent delegation event: %#v %v", messages, err)
	}
	return nil
}
