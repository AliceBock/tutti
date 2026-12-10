import type { ReactNode } from "react";
import type { AgentComposerProps } from "../AgentComposer";
import type { AgentComposerQuoteBlock } from "../model/agentGuiNodeTypes";

export type AgentGUIComposerFooterAccessoryContext = Pick<
  AgentComposerProps,
  | "agentSessionId"
  | "isActive"
  | "isSendingTurn"
  | "isSubmittingPrompt"
  | "composerSettings"
  | "selectedAgentTarget"
> & {
  handoffGroupId?: string | null;
  appendDraftText?: (text: string) => void;
  appendSharedContext?: (context: AgentComposerQuoteBlock) => void;
};

export type AgentGUIComposerFooterAccessoryRenderer = (
  context: AgentGUIComposerFooterAccessoryContext
) => ReactNode;

export interface AgentGUIComposerAccessoryRenderers {
  renderComposerFooterAccessory?: AgentGUIComposerFooterAccessoryRenderer;
  renderComposerToolbarAccessory?: AgentGUIComposerFooterAccessoryRenderer;
}
