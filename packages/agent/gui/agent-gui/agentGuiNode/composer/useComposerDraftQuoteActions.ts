import { useCallback } from "react";
import {
  agentComposerDraftQuotes,
  updateAgentComposerDraft
} from "../model/agentComposerDraft";
import type { AgentComposerDraft } from "../model/agentGuiNodeTypes";

export function useComposerDraftQuoteActions(
  draftScopeKey: string,
  updateScopedDraft: (
    sourceScopeKey: string,
    update: (current: AgentComposerDraft) => AgentComposerDraft
  ) => AgentComposerDraft | null
) {
  const removeDraftQuotes = useCallback(() => {
    updateScopedDraft(draftScopeKey, (currentDraft) =>
      updateAgentComposerDraft(currentDraft, { quotes: [] })
    );
  }, [draftScopeKey, updateScopedDraft]);

  const trimDraftQuote = useCallback(
    (id: string, text: string) => {
      updateScopedDraft(draftScopeKey, (currentDraft) =>
        updateAgentComposerDraft(currentDraft, {
          quotes: agentComposerDraftQuotes(currentDraft).flatMap((quote) => {
            if (quote.id !== id || !quote.source) return [quote];
            return text.trim()
              ? [
                  {
                    ...quote,
                    originalText: quote.originalText ?? quote.text,
                    text
                  }
                ]
              : [];
          })
        })
      );
    },
    [draftScopeKey, updateScopedDraft]
  );

  return { removeDraftQuotes, trimDraftQuote };
}
