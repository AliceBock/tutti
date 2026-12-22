import type { WorkbenchHostActivation } from "@tutti-os/workbench-surface";
import type {
  AgentGUIComposerAppendRequest,
  AgentGUIProps
} from "@tutti-os/agent-gui";
import { desktopAgentGUIOpenSessionActivationType } from "../desktopAgentGUINodeState.ts";

export interface DesktopAgentGUIOpenSessionComposerRequest {
  agentSessionId: string;
  draftPrompt: string;
  sharedContextRefresh?: AgentGUIComposerAppendRequest["sharedContextRefresh"];
  draftQuote?: Parameters<
    NonNullable<AgentGUIProps["hostActions"]["onHandoffConversation"]>
  >[0]["draftQuote"];
  draftQuotes?: AgentGUIComposerAppendRequest["quotes"];
  sharedContext?: AgentGUIComposerAppendRequest["sharedContext"];
  focusComposer: true;
  mode: "append";
  sequence: number;
}

export function toDesktopAgentGUIComposerAppend(
  request: DesktopAgentGUIOpenSessionComposerRequest | null
): AgentGUIComposerAppendRequest | null {
  if (!request) return null;
  const common = {
    agentSessionId: request.agentSessionId,
    sharedContext: request.sharedContext,
    ...(request.sharedContextRefresh
      ? { sharedContextRefresh: request.sharedContextRefresh }
      : {}),
    sequence: request.sequence
  };
  if (request.draftQuotes) {
    return {
      ...common,
      quotes: request.draftQuotes,
      prompt: request.draftPrompt
    };
  }
  if (request.draftQuote) {
    return {
      ...common,
      quote: request.draftQuote,
      ...(request.draftPrompt.trim() ? { prompt: request.draftPrompt } : {})
    };
  }
  return { ...common, prompt: request.draftPrompt };
}

export function clearDesktopAgentGUIOpenSessionComposerRequest(
  current: DesktopAgentGUIOpenSessionComposerRequest | null,
  handledSequence: number
): DesktopAgentGUIOpenSessionComposerRequest | null {
  return current?.sequence === handledSequence ? null : current;
}

export function resolveDesktopAgentGUIOpenSessionComposerActivation(
  activation: WorkbenchHostActivation | null
): DesktopAgentGUIOpenSessionComposerRequest | null {
  if (
    !activation ||
    activation.type !== desktopAgentGUIOpenSessionActivationType ||
    !activation.payload ||
    typeof activation.payload !== "object" ||
    Array.isArray(activation.payload)
  ) {
    return null;
  }

  const payload = activation.payload as {
    agentSessionId?: unknown;
    composerAppend?: unknown;
  };
  if (
    typeof payload.agentSessionId !== "string" ||
    !payload.agentSessionId.trim() ||
    !payload.composerAppend ||
    typeof payload.composerAppend !== "object" ||
    Array.isArray(payload.composerAppend)
  ) {
    return null;
  }
  const draftPrompt = (payload.composerAppend as { draftPrompt?: unknown })
    .draftPrompt;
  if (typeof draftPrompt !== "string" || !draftPrompt.trim()) {
    return null;
  }

  return {
    agentSessionId: payload.agentSessionId.trim(),
    draftPrompt: draftPrompt.trim(),
    focusComposer: true,
    mode: "append",
    sequence: activation.sequence
  };
}
