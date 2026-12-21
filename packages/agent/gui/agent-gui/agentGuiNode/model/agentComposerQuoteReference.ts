import type { AgentComposerQuoteBlock } from "./agentGuiNodeTypes";

export function isAgentComposerReplyReferenceValid(
  quote: AgentComposerQuoteBlock
): boolean {
  const reference = quote.replyReference;
  if (!reference) return true;
  const source = quote.source;
  return Boolean(
    source &&
    isSafeHandoffReferenceId(source.agentSessionId) &&
    isSafeHandoffReferenceId(reference.turnId) &&
    isSafeHandoffReferenceId(reference.messageId) &&
    !/^(seq|message|optimistic|client-submit):/u.test(reference.messageId)
  );
}

export function isSafeHandoffReferenceId(value: string): boolean {
  return (
    value.length > 0 &&
    value.length <= 256 &&
    /^[A-Za-z0-9][A-Za-z0-9._:@/-]*$/u.test(value)
  );
}
