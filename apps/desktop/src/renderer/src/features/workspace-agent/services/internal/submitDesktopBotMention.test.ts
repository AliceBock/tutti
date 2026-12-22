import assert from "node:assert/strict";
import { test } from "node:test";
import type { BotClient } from "@tutti-os/client-tuttid-ts";
import { submitDesktopBotMention } from "./submitDesktopBotMention.ts";

const source = { workspaceId: "workspace", agentSessionId: "source" };

test("a directory outage leaves an ordinary @ message to the Agent composer", async () => {
  const botClient = {
    list: async () => {
      throw new Error("503");
    }
  } as unknown as BotClient;
  assert.equal(
    await submitDesktopBotMention(botClient, {
      ...source,
      prompt: "@src/main.ts 解释这段代码"
    }),
    false
  );
});

test("a matched Bot call failure remains explicit and never falls back", async () => {
  const botClient = {
    list: async () => ({ items: [{ id: "bot", name: "Reviewer" }] }),
    call: async () => {
      throw new Error("call rejected");
    }
  } as unknown as BotClient;
  await assert.rejects(
    submitDesktopBotMention(botClient, {
      ...source,
      prompt: "@Reviewer 请检查"
    })!,
    /call rejected/
  );
});

test("only the invocation directive carries Full Access to the Bot call", async () => {
  const sent: Parameters<BotClient["call"]>[2][] = [];
  const botClient = {
    list: async () => ({
      items: [{ id: "bot", name: "Reviewer", permission: "full-access" }]
    }),
    call: async (
      _workspace: string,
      _bot: string,
      body: (typeof sent)[number]
    ) => {
      sent.push(body);
    }
  } as unknown as BotClient;
  await submitDesktopBotMention(botClient, {
    ...source,
    prompt: "@Reviewer Check this text\n/allow-full-access"
  });
  await submitDesktopBotMention(botClient, {
    ...source,
    prompt: "@Reviewer /allow-full-access\nRead the specified fixture"
  });
  assert.equal(sent[0]?.permission, undefined);
  assert.equal(sent[1]?.permission, "full-access");
  assert.equal(sent[1]?.prompt, "Read the specified fixture");
});
