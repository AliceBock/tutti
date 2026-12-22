import {
  appendAgentComposerDraftQuote,
  agentComposerDraftConnectors,
  agentComposerDraftFiles,
  agentComposerDraftPrompt,
  emptyAgentComposerDraft,
  updateAgentComposerDraft
} from "../model/agentComposerDraft";
import type {
  AgentComposerDraft,
  AgentComposerDraftFile,
  AgentComposerQuoteBlock
} from "../model/agentGuiNodeTypes";
import { resolveAgentComposerDraftScopeKey } from "../model/agentComposerDraftScope";
import { setAgentComposerSharedContext } from "../model/agentComposerDraftQuotes";

/**
 * One host-issued append into an existing composer draft. Quote, prompt, and
 * shared context are independent, including when the user has an unsent draft.
 */
export type AgentGUIComposerAppendRequest = {
  agentSessionId?: string;
  sharedContext?: AgentComposerQuoteBlock | null;
  /**
   * `existing-only` advances an existing reference after a failed target read.
   * `delivered` advances an existing manual reference and removes a stale
   * automatic one after the target confirms it already received the revision.
   */
  sharedContextRefresh?:
    | "auto"
    | "existing-only"
    | "delivered"
    | "empty"
    | "keep";
  sequence: number;
} & (
  | {
      connectorKey: string;
      files?: never;
      prompt?: never;
      quote?: never;
      quotes?: never;
    }
  | {
      connectorKey?: never;
      files: readonly AgentComposerDraftFile[];
      prompt?: string;
      quote?: never;
      quotes?: never;
    }
  | {
      connectorKey?: never;
      files?: never;
      prompt: string;
      quote?: AgentComposerQuoteBlock;
      quotes?: never;
    }
  | {
      connectorKey?: never;
      files?: never;
      prompt?: string;
      quote: AgentComposerQuoteBlock;
      quotes?: never;
    }
  | {
      connectorKey?: never;
      files?: never;
      prompt?: string;
      quote?: never;
      quotes: readonly AgentComposerQuoteBlock[];
    }
);

export function appendAgentGUIComposerConnector(
  draft: AgentComposerDraft,
  connectorKey: string
): AgentComposerDraft {
  const normalizedConnectorKey = connectorKey.trim();
  if (!normalizedConnectorKey) {
    return draft;
  }
  const connectors = agentComposerDraftConnectors(draft);
  if (
    connectors.some(
      (connector) => connector.connectorKey === normalizedConnectorKey
    )
  ) {
    return draft;
  }
  return updateAgentComposerDraft(draft, {
    connectors: [...connectors, { connectorKey: normalizedConnectorKey }]
  });
}

export function appendAgentGUIComposerPrompt(
  draft: AgentComposerDraft,
  incomingPrompt: string
): AgentComposerDraft {
  const normalizedPrompt = incomingPrompt.trim();
  if (!normalizedPrompt) return draft;
  const currentPrompt = agentComposerDraftPrompt(draft);
  if (currentPrompt.includes(normalizedPrompt)) {
    return draft;
  }
  const separator = currentPrompt && !/\s$/u.test(currentPrompt) ? " " : "";
  return updateAgentComposerDraft(draft, {
    prompt: `${currentPrompt}${separator}${normalizedPrompt} `
  });
}

export function appendAgentGUIComposerFiles(
  draft: AgentComposerDraft,
  incomingFiles: readonly AgentComposerDraftFile[]
): AgentComposerDraft {
  const files = agentComposerDraftFiles(draft);
  const knownIds = new Set(files.map((file) => file.id));
  for (const file of incomingFiles) {
    if (!knownIds.has(file.id)) {
      knownIds.add(file.id);
      files.push({ ...file });
    }
  }
  return updateAgentComposerDraft(draft, { files });
}

export function resolveAgentGUIComposerAppendRequest(input: {
  activeConversationId: string | null;
  draftByScopeKey: Record<string, AgentComposerDraft>;
  handledSequence: number | null;
  request?: AgentGUIComposerAppendRequest | null;
}): {
  draftKey: string;
  nextDraft: AgentComposerDraft;
  sequence: number;
} | null {
  const {
    activeConversationId,
    draftByScopeKey,
    handledSequence,
    request = null
  } = input;
  if (!request || handledSequence === request.sequence) {
    return null;
  }
  const targetAgentSessionId = request.agentSessionId?.trim() ?? "";
  if (
    targetAgentSessionId &&
    targetAgentSessionId !== (activeConversationId?.trim() ?? "")
  ) {
    return null;
  }
  const draftKey = resolveAgentComposerDraftScopeKey({
    agentSessionId: activeConversationId
  });
  const currentDraft = draftByScopeKey[draftKey] ?? emptyAgentComposerDraft();
  const quotes = request.quotes ?? (request.quote ? [request.quote] : []);
  const draftWithQuotes = quotes.reduce(
    appendAgentComposerDraftQuote,
    currentDraft
  );
  const nextDraft = appendAgentGUIComposerConnector(
    appendAgentGUIComposerFiles(
      appendAgentGUIComposerPrompt(draftWithQuotes, request.prompt ?? ""),
      request.files ?? []
    ),
    request.connectorKey ?? ""
  );
  return {
    draftKey,
    nextDraft:
      request.sharedContext === undefined
        ? nextDraft
        : setAgentComposerSharedContext(nextDraft, request.sharedContext, {
            mode: request.sharedContextRefresh ?? "auto"
          }),
    sequence: request.sequence
  };
}
