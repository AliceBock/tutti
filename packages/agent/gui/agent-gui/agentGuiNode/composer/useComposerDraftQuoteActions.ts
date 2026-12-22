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
  const removeDraftQuotes = useCallback(
    (batchId?: string) => {
      updateScopedDraft(draftScopeKey, (currentDraft) =>
        updateAgentComposerDraft(currentDraft, {
          quotes: agentComposerDraftQuotes(currentDraft).filter(
            (quote) =>
              quote.handoffSharedContext || quote.handoffBatchId !== batchId
          )
        })
      );
    },
    [draftScopeKey, updateScopedDraft]
  );

  const removeDraftQuote = useCallback(
    (id: string) => {
      updateScopedDraft(draftScopeKey, (currentDraft) =>
        updateAgentComposerDraft(currentDraft, {
          quotes: agentComposerDraftQuotes(currentDraft).filter(
            (quote) => quote.id !== id
          )
        })
      );
    },
    [draftScopeKey, updateScopedDraft]
  );

  const removeSharedContext = useCallback(() => {
    updateScopedDraft(draftScopeKey, (currentDraft) =>
      updateAgentComposerDraft(currentDraft, {
        quotes: agentComposerDraftQuotes(currentDraft).filter(
          (quote) => !quote.handoffSharedContext
        )
      })
    );
  }, [draftScopeKey, updateScopedDraft]);

  const trimDraftQuote = useCallback(
    (id: string, text: string) => {
      updateScopedDraft(draftScopeKey, (currentDraft) =>
        updateAgentComposerDraft(currentDraft, {
          quotes: agentComposerDraftQuotes(currentDraft).flatMap((quote) => {
            if (
              quote.id !== id ||
              !quote.source ||
              quote.replyReference ||
              quote.sessionReference
            ) {
              return [quote];
            }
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

  return {
    removeDraftQuote,
    removeDraftQuotes,
    removeSharedContext,
    trimDraftQuote
  };
}
