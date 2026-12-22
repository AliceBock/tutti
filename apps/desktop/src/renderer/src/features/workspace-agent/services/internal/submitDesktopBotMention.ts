import type { BotClient, BotReference } from "@tutti-os/client-tuttid-ts";

export function submitDesktopBotMention(
  bots: BotClient,
  input: { workspaceId: string; agentSessionId: string; prompt: string }
): Promise<boolean> | null {
  const mention = /^@(?:"([^"\r\n]+)"|([^\s@[\]()]+))\s+([\s\S]+)$/u.exec(
    input.prompt.trim()
  );
  if (!mention) return null;
  return dispatchMention(
    bots,
    input,
    mention[1] ?? mention[2] ?? "",
    mention[3] ?? ""
  );
}

async function dispatchMention(
  bots: BotClient,
  input: { workspaceId: string; agentSessionId: string },
  name: string,
  request: string
): Promise<boolean> {
  const published = await bots.list().catch(() => null);
  if (!published) return false;
  const matches = published.items.filter(
    (bot) => bot.name.toLowerCase() === name.toLowerCase()
  );
  const bot = matches[0];
  if (matches.length !== 1 || !bot) {
    if (matches.length > 1) throw new Error("ambiguous_bot_name");
    return false;
  }
  const references: BotReference[] = [];
  const continuationLine = /^\/continue[ \t]+(.+)$/mu.exec(request);
  const allowWrite = /^\/allow-write[ \t]*$/mu.test(request);
  const fullAccess = /^\/allow-full-access[ \t]*\r?\n/u;
  const permission = fullAccess.test(request) ? "full-access" : undefined;
  const prompt = request
    .replace(fullAccess, "")
    .replace(/^\/continue[ \t]+.+$/mu, "")
    .replace(/^\/allow-write[ \t]*$/mu, "")
    .replace(
      /\[\[message:([^\]\s/#]+)(?:\/([^\]\s]+))?\]\]/gu,
      (_match, first: string, second?: string) => {
        references.push(
          second
            ? {
                sessionId: decodeURIComponent(first),
                messageId: decodeURIComponent(second)
              }
            : { messageId: decodeURIComponent(first) }
        );
        return "";
      }
    )
    .trim();
  await bots.call(input.workspaceId, bot.id, {
    id: crypto.randomUUID(),
    prompt,
    sourceSessionId: input.agentSessionId,
    references,
    allowWrite,
    ...(permission ? { permission } : {}),
    continuation: continuationLine?.[1]?.trim()
  });
  return true;
}
