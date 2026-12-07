import type { AgentConversationRailSessionPage } from "../../../agentConversationRailContracts";

export async function requestNextConversationRailSectionPage({
  knownSessionIds,
  startCursor,
  signal,
  request
}: {
  knownSessionIds: readonly string[];
  startCursor: string | null;
  signal: AbortSignal;
  request: (cursor?: string) => Promise<AgentConversationRailSessionPage>;
}): Promise<AgentConversationRailSessionPage> {
  const known = new Set(knownSessionIds);
  const requestedCursors = new Set<string>();
  let cursor = startCursor || undefined;
  while (true) {
    if (cursor) requestedCursors.add(cursor);
    const page = await request(cursor);
    if (
      signal.aborted ||
      !page.hasMore ||
      !page.nextCursor ||
      requestedCursors.has(page.nextCursor) ||
      page.sessions.some((session) => !known.has(session.agentSessionId))
    ) {
      return page;
    }
    // Sessions included earlier as members of a Handoff card can occupy
    // subsequent cursor pages. Keep going until the request adds history.
    cursor = page.nextCursor;
  }
}
