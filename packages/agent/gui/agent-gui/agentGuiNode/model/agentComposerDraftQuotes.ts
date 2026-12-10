import { translate } from "../../../i18n";
import { createAgentSessionMarkdownLink } from "../agentRichText/agentMentionMarkdown";
import type { AgentPromptContentBlock } from "../../../shared/contracts/dto";
import type {
  AgentComposerDraft,
  AgentComposerDraftContent,
  AgentComposerQuoteBlock,
  AgentComposerSupplementaryBlock
} from "./agentGuiNodeTypes";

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
  const text = quote.source ? quote.text : quote.text.trim();
  if (
    !text.trim() ||
    agentComposerDraftQuotes(draft).some((item) =>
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

export function setAgentComposerSharedContext(
  draft: AgentComposerDraft,
  next: AgentComposerQuoteBlock | null
): AgentComposerDraft {
  const current = agentComposerDraftQuotes(draft).find(
    (quote) => quote.handoffSharedContext
  );
  if (
    current?.handoffSharedContext?.manual &&
    !next?.handoffSharedContext?.manual
  ) {
    return draft;
  }
  if (!current && !next) return draft;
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
