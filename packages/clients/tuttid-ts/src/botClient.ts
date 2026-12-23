import {
  cancelBotCall,
  changeBotExperience,
  deleteBot,
  deleteBotTrigger,
  listBotCalls,
  listBotExperience,
  listBots,
  listBotTargets,
  getBotHandoffMaterials,
  putBotHandoffMaterials,
  type BotHandoffMaterialsInput,
  listBotTriggers,
  saveBot,
  saveBotTrigger,
  startBotCall,
  type BotCallInput,
  type BotExperienceInput,
  type BotSaveInput,
  type BotTarget,
  type BotTriggerInput
} from "./generated/index.ts";
import type { Client } from "./generated/client/index.ts";
import { createAgentProvidersClient } from "./agentProvidersClient.ts";
import { unwrapData } from "./tuttidClientResponse.ts";

export type BotClient = ReturnType<typeof createBotClient>;

export function createBotClient(client: Client) {
  const { getAgentProviderComposerOptions } =
    createAgentProvidersClient(client);
  return {
    launchOptions(
      workspaceId: string,
      target: Pick<BotTarget, "id" | "provider">,
      model?: string,
      signal?: AbortSignal
    ) {
      return getAgentProviderComposerOptions(
        target.provider,
        {
          section: "core",
          workspaceId,
          agentTargetId: target.id,
          waitForFreshModelCatalog: true,
          ...(model ? { settings: { model } } : {})
        },
        { signal }
      );
    },
    async targets(workspaceId: string) {
      const { items } = unwrapData(
        await listBotTargets({ client, path: { workspaceId } }),
        "list Bot targets"
      );
      return items;
    },
    async handoffMaterials(
      workspaceId: string,
      sessionId: string,
      signal?: AbortSignal
    ) {
      return unwrapData(
        await getBotHandoffMaterials({
          client,
          path: { workspaceId, sessionId },
          signal
        }),
        "read Handoff materials"
      );
    },
    async saveHandoffMaterials(
      workspaceId: string,
      sessionId: string,
      body: BotHandoffMaterialsInput
    ) {
      return unwrapData(
        await putBotHandoffMaterials({
          client,
          path: { workspaceId, sessionId },
          body
        }),
        "save Handoff materials"
      );
    },
    async list() {
      return unwrapData(await listBots({ client }), "list Bots");
    },
    async save(body: BotSaveInput) {
      return unwrapData(await saveBot({ client, body }), "save Bot");
    },
    async delete(botId: string) {
      return unwrapData(
        await deleteBot({ client, path: { botId } }),
        "delete Bot"
      );
    },
    async calls(workspaceId: string, botId: string, sourceSessionId?: string) {
      return unwrapData(
        await listBotCalls({
          client,
          path: { workspaceId, botId },
          query: { sourceSessionId }
        }),
        "list Bot calls"
      );
    },
    async call(workspaceId: string, botId: string, body: BotCallInput) {
      return unwrapData(
        await startBotCall({ client, path: { workspaceId, botId }, body }),
        "call Bot"
      );
    },
    async cancel(workspaceId: string, botId: string, callId: string) {
      return unwrapData(
        await cancelBotCall({ client, path: { workspaceId, botId, callId } }),
        "cancel Bot call"
      );
    },
    async experience(
      workspaceId: string,
      botId: string,
      query?: string,
      sourceSessionId?: string,
      signal?: AbortSignal
    ) {
      return unwrapData(
        await listBotExperience({
          client,
          path: { workspaceId, botId },
          query: { sourceSessionId, query },
          signal
        }),
        "list Bot experience"
      );
    },
    async changeExperience(
      workspaceId: string,
      botId: string,
      body: BotExperienceInput
    ) {
      return unwrapData(
        await changeBotExperience({
          client,
          path: { workspaceId, botId },
          body
        }),
        "change Bot experience"
      );
    },
    async triggers(workspaceId: string, botId: string) {
      return unwrapData(
        await listBotTriggers({ client, path: { workspaceId, botId } }),
        "list Bot triggers"
      );
    },
    async deleteTrigger(workspaceId: string, botId: string, triggerId: string) {
      return unwrapData(
        await deleteBotTrigger({
          client,
          path: { workspaceId, botId, triggerId }
        }),
        "delete Bot trigger"
      );
    },
    async saveTrigger(
      workspaceId: string,
      botId: string,
      body: BotTriggerInput
    ) {
      return unwrapData(
        await saveBotTrigger({ client, path: { workspaceId, botId }, body }),
        "save Bot trigger"
      );
    }
  };
}
