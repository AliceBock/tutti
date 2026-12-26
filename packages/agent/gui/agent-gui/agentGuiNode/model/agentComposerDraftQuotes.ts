import { translate } from "../../../i18n";
import { createAgentSessionMarkdownLink } from "../agentRichText/agentMentionMarkdown";
import type { AgentPromptContentBlock } from "../../../shared/contracts/dto";
import type {
  AgentComposerDraft,
  AgentComposerDraftContent,
  AgentComposerQuoteBlock,
  AgentComposerSupplementaryBlock
} from "./agentGuiNodeTypes";
import {
  isAgentComposerBatchReferenceValid,
  isAgentComposerReplyReferenceValid
} from "./agentComposerQuoteReference";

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
  if (quote.handoffBatchId && !isAgentComposerBatchReferenceValid(quote)) {
    return draft;
  }
  const existingQuotes = agentComposerDraftQuotes(draft);
  if (
    quote.replyReference &&
    existingQuotes.some(
      (item) =>
        item.replyReference?.turnId === quote.replyReference?.turnId &&
        item.replyReference?.messageId === quote.replyReference?.messageId &&
        item.source?.agentSessionId === quote.source?.agentSessionId &&
        item.source?.workspaceId === quote.source?.workspaceId
    )
  ) {
    return draft;
  }
  if (
    quote.sessionReference &&
    existingQuotes.some(
      (item) =>
        item.sessionReference &&
        item.source?.agentSessionId === quote.source?.agentSessionId &&
        item.source?.workspaceId === quote.source?.workspaceId
    )
  )
    return draft;
  const isReference = quote.replyReference || quote.sessionReference;
  const text = isReference
    ? quote.text
    : quote.source
      ? quote.text
      : quote.text.trim();
  if (
    (!text.trim() && !isReference) ||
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
    // A recipient delta may advance materials independently of Git. A failed
    // target read has no authority to drop an already previewed materials card.
    if (mode === "existing-only" && currentRef.materialsRevision) return draft;
    if (
      mode === "auto" &&
      (currentRef.materialsRevision || nextRef.materialsRevision)
    ) {
      if (
        nextRef.sharedId !== currentRef.sharedId ||
        (nextRef.revision > 0 && nextRef.revision < currentRef.revision) ||
        (nextRef.materialsRevision &&
          nextRef.materialsRevision < (currentRef.materialsRevision ?? 0))
      )
        return draft;
      if (currentRef.manual && !nextRef.revision) {
        const git =
          current.sharedCommitPreview ??
          (currentRef.materialsRevision ? undefined : current.text);
        if (!git) return draft;
        return replaceAgentComposerSharedContext(draft, {
          ...next,
          text: git + "\n" + next.text,
          sharedCommitPreview: git,
          handoffSharedContext: {
            ...currentRef,
            materialsRevision: nextRef.materialsRevision
          }
        });
      }
      return replaceAgentComposerSharedContext(
        draft,
        currentRef.manual
          ? { ...next, handoffSharedContext: { ...nextRef, manual: true } }
          : next
      );
    }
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
    if (quote.handoffBatchId) {
      if (!isAgentComposerBatchReferenceValid(quote)) return [];
      const source = quote.source!;
      const author = quote.replyReference?.author;
      const heading = translate(
        author === "user"
          ? "agentHost.agentGui.handoffBatchUserSource"
          : quote.sessionReference
            ? "agentHost.agentGui.handoffBatchSessionSource"
            : "agentHost.agentGui.handoffReplyAttribution",
        { agent: source.agentLabel }
      );
      const text = forDisplay
        ? createAgentSessionMarkdownLink({
            ...source,
            label: heading,
            withAtPrefix: false,
            replyReference: quote.replyReference
          })
        : quote.sessionReference
          ? translate("agentHost.agentGui.handoffBatchSessionReference", {
              workspace: source.workspaceId,
              session: source.agentSessionId
            })
          : translate("agentHost.agentGui.handoffBatchMessageReference", {
              workspace: source.workspaceId,
              session: source.agentSessionId,
              turn: quote.replyReference!.turnId,
              message: quote.replyReference!.messageId,
              author: author!
            });
      return [
        {
          type: "text" as const,
          text: forDisplay ? text : heading + "\n" + text
        }
      ];
    }
    if (quote.sessionReference) return [];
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
