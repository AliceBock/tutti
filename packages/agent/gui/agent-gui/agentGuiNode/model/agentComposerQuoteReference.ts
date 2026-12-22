import type { AgentComposerQuoteBlock } from "./agentGuiNodeTypes";

export function isAgentComposerReplyReferenceValid(
  quote: Pick<AgentComposerQuoteBlock, "source" | "replyReference">
): boolean {
  const reference = quote.replyReference;
  if (!reference) return true;
  const source = quote.source;
  return Boolean(
    source &&
    isSafeHandoffReferenceId(source.agentSessionId) &&
    (!reference.author ||
      reference.author === "user" ||
      reference.author === "assistant") &&
    isSafeHandoffReferenceId(reference.turnId) &&
    isSafeHandoffReferenceId(reference.messageId) &&
    (!/^(seq|message|optimistic|client-submit):/u.test(reference.messageId) ||
      (reference.author === "user" &&
        reference.messageId.startsWith("client-submit:user:")))
  );
}

export function isAgentComposerBatchReferenceValid(
  quote: AgentComposerQuoteBlock
): boolean {
  if (
    !quote.handoffBatchId ||
    !quote.source ||
    !isSafeHandoffReferenceId(quote.source.workspaceId) ||
    !isSafeHandoffReferenceId(quote.source.agentSessionId) ||
    quote.handoffSharedContext ||
    quote.originalText !== undefined
  )
    return false;
  if (quote.sessionReference) return !quote.replyReference;
  return (
    Boolean(quote.replyReference?.author) &&
    isAgentComposerReplyReferenceValid(quote)
  );
}

export function isSafeHandoffReferenceId(value: string): boolean {
  return (
    value.length > 0 &&
    value.length <= 256 &&
    /^[A-Za-z0-9][A-Za-z0-9._:@/-]*$/u.test(value)
  );
}
