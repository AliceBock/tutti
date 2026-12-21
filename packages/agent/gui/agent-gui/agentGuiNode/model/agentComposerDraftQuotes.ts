import { translate } from "../../../i18n";
import { createAgentSessionMarkdownLink } from "../agentRichText/agentMentionMarkdown";
import type { AgentPromptContentBlock } from "../../../shared/contracts/dto";
import type {
  AgentComposerDraft,
  AgentComposerDraftContent,
  AgentComposerQuoteBlock,
  AgentComposerSupplementaryBlock
} from "./agentGuiNodeTypes";
import { isAgentComposerReplyReferenceValid } from "./agentComposerQuoteReference";

export function agentComposerDraftQuotes(
  draft: AgentComposerDraftContent
): AgentComposerQuoteBlock[] {
  return draft
    .filter((block): block is AgentComposerQuoteBlock => block.type === "quote")
    .map((quote) => ({ ...quote }));
}

export function appendAgentComposerDraftQuote(
  draft: AgentComposerDraft,
  quote: AgentComposerQuoteBlock
): AgentComposerDraft {
  if (quote.handoffSharedContext) {
    return setAgentComposerSharedContext(draft, quote);
  }
  const existingQuotes = agentComposerDraftQuotes(draft);
  if (
    quote.replyReference &&
    existingQuotes.some(
      (item) =>
        item.replyReference?.turnId === quote.replyReference?.turnId &&
        item.replyReference?.messageId === quote.replyReference?.messageId &&
        item.source?.agentSessionId === quote.source?.agentSessionId
    )
  ) {
    return draft;
  }
  const text = quote.replyReference
    ? quote.text
    : quote.source
      ? quote.text
      : quote.text.trim();
  if (
    (!text.trim() && !quote.replyReference) ||
    existingQuotes.some((item) =>
      quote.source ? item.id === quote.id : !item.source && item.text === text
    )
  ) {
    return draft;
  }
  const supplementaryBlocks = draft.slice(
    1
  ) as AgentComposerSupplementaryBlock[];
  return [draft[0], ...supplementaryBlocks, { ...quote, text }];
}

export type AgentComposerSharedContextMode =
  | "auto"
  | "existing-only"
  | "delivered"
  | "empty"
  | "keep";

export function setAgentComposerSharedContext(
  draft: AgentComposerDraft,
  next: AgentComposerQuoteBlock | null,
  options: { mode?: AgentComposerSharedContextMode } = {}
): AgentComposerDraft {
  const mode = options.mode ?? "auto";
  const current = agentComposerDraftQuotes(draft).find(
    (quote) => quote.handoffSharedContext
  );
  const currentRef = current?.handoffSharedContext;
  const nextRef = next?.handoffSharedContext;

  if (mode === "keep") {
    return draft;
  }

  if (mode === "empty") {
    if (!currentRef || currentRef.manual) return draft;
    return replaceAgentComposerSharedContext(draft, null);
  }

  if (mode === "delivered") {
    if (!currentRef) return draft;
    if (!currentRef.manual) {
      // The target already received this revision. Automatic delivery is
      // deduplicated by removing the stale automatic reference.
      return replaceAgentComposerSharedContext(draft, null);
    }
    if (
      !nextRef ||
      nextRef.sharedId !== currentRef.sharedId ||
      nextRef.revision <= currentRef.revision
    ) {
      return draft;
    }
    return replaceAgentComposerSharedContext(draft, {
      ...next,
      handoffSharedContext: { ...nextRef, manual: true }
    });
  }

  if (mode === "existing-only" && (!currentRef || !next)) {
    return draft;
  }
  if (currentRef?.manual && !next) {
    return draft;
  }
  let resolvedNext = next;
  if (currentRef && nextRef && !nextRef.manual) {
    if (
      nextRef.sharedId !== currentRef.sharedId ||
      nextRef.revision <= currentRef.revision
    ) {
      return draft;
    }
    // Advance both automatic and manual references. A manual reference keeps
    // its manual intent so the send is not rejected as stale.
    resolvedNext = {
      ...next,
      handoffSharedContext: {
        ...nextRef,
        ...(currentRef.manual ? { manual: true } : {})
      }
    };
  }
  if (!current && !resolvedNext) return draft;
  return replaceAgentComposerSharedContext(draft, resolvedNext);
}

function replaceAgentComposerSharedContext(
  draft: AgentComposerDraft,
  next: AgentComposerQuoteBlock | null
): AgentComposerDraft {
  const [text, ...blocks] = draft;
  return [
    text,
    ...blocks.filter(
      (block) => block.type !== "quote" || !block.handoffSharedContext
    ),
    ...(next ? [next] : [])
  ];
}

export function agentPromptSharedContextQuotes(
  blocks: readonly AgentPromptContentBlock[]
): AgentComposerQuoteBlock[] {
  return blocks.flatMap(({ handoffSharedContext, text }) =>
    handoffSharedContext && text
      ? [{ type: "quote", id: "group-context", text, handoffSharedContext }]
      : []
  );
}

export function agentComposerQuotePromptContent(
  quotes: readonly AgentComposerQuoteBlock[],
  forDisplay = false
): AgentPromptContentBlock[] {
  return quotes.flatMap((quote) => {
    if (quote.handoffSharedContext) {
      return forDisplay
        ? []
        : [
            {
              type: "text" as const,
              text: quote.text,
              handoffSharedContext: quote.handoffSharedContext
            }
          ];
    }
    if (quote.replyReference) {
      if (!isAgentComposerReplyReferenceValid(quote)) return [];
      const source = quote.source!;
      const { turnId, messageId } = quote.replyReference;
      const heading = translate("agentHost.agentGui.handoffReplyAttribution", {
        agent: source.agentLabel
      });
      if (forDisplay) {
        return [
          {
            type: "text" as const,
            text: createAgentSessionMarkdownLink({
              ...source,
              label: heading,
              withAtPrefix: false,
              replyReference: quote.replyReference
            })
          }
        ];
      }
      return [
        {
          type: "text" as const,
          text: `${heading}\n${translate(
            "agentHost.agentGui.handoffReplyReferenceContext",
            {
              session: source.agentSessionId,
              turn: turnId,
              message: messageId
            }
          )}`
        }
      ];
    }
    const text = quote.source ? quote.text : quote.text.trim();
    if (!text.trim()) return [];
    const excerpt = text
      .split(/\r\n?|[\n\u2028\u2029]/u)
      .map((line) => `> ${line}`)
      .join("\n");
    const source = quote.source;
    if (!source) return [{ type: "text" as const, text: excerpt }];
    const link = createAgentSessionMarkdownLink({
      ...source,
      label: source.title,
      withAtPrefix: true
    });
    const attribution = translate(
      "agentHost.agentGui.handoffReplyAttribution",
      { agent: source.agentLabel }
    );
    const heading = `${attribution} ${link}`;
    const context = forDisplay
      ? heading
      : `${heading}\n${translate("agentHost.agentGui.handoffReplyContext")}`;
    return [{ type: "text" as const, text: [context, excerpt].join("\n\n") }];
  });
}
