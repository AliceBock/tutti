import assert from "node:assert/strict";
import test from "node:test";
import type { WorkspaceAgentSessionDetailResponse } from "@tutti-os/client-tuttid-ts";
import { resolveDesktopAgentHandoffSession } from "./resolveDesktopAgentHandoffSession.ts";
import { validateDesktopHandoffBatch } from "./validateDesktopHandoffBatch.ts";
import {
  DesktopHandoffReferenceError,
  DesktopHandoffTargetCapabilityError,
  prepareDesktopHandoff
} from "./prepareDesktopHandoff.ts";

const v3 = {
  sharedId: "group-1",
  commit: {
    revision: 3,
    note: "note",
    sourceSessionId: "source",
    updatedAtUnixMs: 1,
    commit: { repository: "repo", branch: "main", sha: "sha3" }
  }
};

function serviceFor(input: { target?: unknown; targetError?: boolean }) {
  return {
    getSnapshot: () => ({
      sessions: [{ agentSessionId: "source", handoffGroupId: "group" }]
    }),
    async resolveHandoffSession() {
      return "target-session";
    },
    async getHandoffShared(
      _workspaceId: string,
      _source: string,
      _signal?: AbortSignal,
      target?: string
    ) {
      if (!target) return v3;
      if (input.targetError) throw new Error("target read failed");
      return input.target ?? {};
    },
    async previewHandoffSharedCommit() {
      return v3.commit.commit;
    },
    async recordHandoffSharedCommit() {
      return v3;
    }
  };
}

const baseDependencies = {
  syncSharedCommit: async () => ({ status: "unchanged" as const, snapshot: v3 })
};

const quote = { id: "quote-1", text: "excerpt", type: "quote" as const };

test("a recipient can receive a group decision without receiving Git again", async () => {
  const target = {
    sharedId: "group-1",
    materialsRevision: 4,
    materialPreview: "Local commit only"
  };
  const prepared = await prepareDesktopHandoff(
    {
      agentTargetId: "local:target",
      sourceAgentSessionId: "source",
      workspaceId: "workspace-1",
      draftPrompt: "Review",
      draftQuote: quote
    },
    { ...baseDependencies, service: serviceFor({ target }) }
  );
  assert.deepEqual(prepared.sharedSnapshot, target);
  assert.equal(prepared.sharedContextRefresh, "auto");
  assert.equal(prepared.draftPrompt, "Review");
});

test("delivered targets use the trusted sync snapshot and retain the quote", async () => {
  const prepared = await prepareDesktopHandoff(
    {
      agentTargetId: "local:target",
      sourceAgentSessionId: "source",
      workspaceId: "workspace-1",
      draftPrompt: "",
      draftQuote: quote
    },
    {
      ...baseDependencies,
      service: serviceFor({ target: { sharedId: "group-1", delivered: true } })
    }
  );

  assert.equal(prepared.targetSharedState, "delivered");
  assert.equal(prepared.sharedContextRefresh, "delivered");
  assert.deepEqual(prepared.draftQuote, quote);
  assert.equal(prepared.sharedSnapshot, v3);
});

test("a failed target read keeps the snapshot already read by sync", async () => {
  const prepared = await prepareDesktopHandoff(
    {
      agentTargetId: "local:target",
      sourceAgentSessionId: "source",
      workspaceId: "workspace-1",
      draftPrompt: "",
      draftQuote: quote
    },
    {
      ...baseDependencies,
      syncSharedCommit: async () => ({ status: "skipped", snapshot: v3 }),
      service: serviceFor({ targetError: true })
    }
  );

  assert.equal(prepared.targetSharedState, "failed");
  assert.equal(prepared.sharedContextRefresh, "existing-only");
  assert.equal(prepared.sharedSnapshot, v3);
});

test("rejects an invalid reply reference before opening the target", async () => {
  await assert.rejects(
    prepareDesktopHandoff(
      {
        agentTargetId: "local:target",
        sourceAgentSessionId: "source",
        workspaceId: "workspace-1",
        draftPrompt: "",
        draftQuote: {
          ...quote,
          source: {
            agentLabel: "Source",
            agentSessionId: "source",
            title: "Source",
            workspaceId: "workspace-1"
          },
          replyReference: { turnId: "", messageId: "message-1" }
        }
      },
      {
        ...baseDependencies,
        service: serviceFor({ target: v3 })
      }
    ),
    DesktopHandoffReferenceError
  );
});

test("keeps existing shared context when neither sync nor target read yields a snapshot", async () => {
  const prepared = await prepareDesktopHandoff(
    {
      agentTargetId: "local:target",
      sourceAgentSessionId: "source",
      workspaceId: "workspace-1",
      draftPrompt: "",
      draftQuote: quote
    },
    {
      ...baseDependencies,
      syncSharedCommit: async () => ({ status: "skipped" }),
      service: serviceFor({ targetError: true })
    }
  );

  assert.equal(prepared.targetSharedState, "failed");
  assert.equal(prepared.sharedContextRefresh, "keep");
  assert.equal(prepared.sharedSnapshot, null);
});

test("whole-conversation handoff carries no role instruction", async () => {
  const prepared = await prepareDesktopHandoff(
    {
      agentTargetId: "local:target",
      sourceAgentSessionId: "source",
      workspaceId: "workspace-1",
      draftPrompt: "BACKGROUND"
    },
    {
      ...baseDependencies,
      service: serviceFor({ target: {} })
    }
  );

  assert.equal(prepared.draftPrompt, "BACKGROUND");
  assert.equal(prepared.sharedContextRefresh, "empty");
  assert.equal(prepared.sharedSnapshot, null);
});

const newConversation = {
  agentTargetId: "local:target",
  sourceAgentSessionId: "source",
  workspaceId: "workspace-1",
  draftPrompt: "BACKGROUND",
  createNewHandoffSession: true
};

test("a whole-session transfer overlaps Git preview with creation but publishes only to a resolved destination", async () => {
  const calls: string[] = [];
  const service = {
    ...serviceFor({ target: v3 }),
    async resolveHandoffSession() {
      calls.push("start");
      await Promise.resolve();
      calls.push("ready");
      return "target-session";
    },
    async previewHandoffSharedCommit() {
      calls.push("preview");
      return { ...v3.commit.commit, sha: "next" };
    },
    async recordHandoffSharedCommit() {
      calls.push("record");
      return v3;
    }
  };
  const prepared = await prepareDesktopHandoff(newConversation, { service });
  assert.ok(calls.indexOf("preview") < calls.indexOf("ready"));
  assert.deepEqual(
    calls.filter((c) => c !== "start"),
    ["preview", "ready", "record"]
  );
  assert.equal(prepared.agentSessionId, "target-session");
  assert.equal(prepared.draftPrompt, "BACKGROUND");
});

test("failed whole-session creation cancels the speculative read without publishing a commit", async () => {
  let signal: AbortSignal | undefined;
  const service = {
    ...serviceFor({}),
    async resolveHandoffSession(): Promise<string> {
      throw new Error("create failed");
    },
    async previewHandoffSharedCommit(
      _ws: string,
      _source: string,
      abort?: AbortSignal
    ) {
      signal = abort;
      return v3.commit.commit;
    },
    async recordHandoffSharedCommit() {
      return assert.fail("no commit before a destination exists");
    }
  };
  await assert.rejects(
    prepareDesktopHandoff(newConversation, { service }),
    /create failed/
  );
  assert.ok(signal?.aborted);
});

test("the first transfer waits for live membership before asking for Git", async () => {
  let live = false;
  let previews = 0;
  const service = {
    ...serviceFor({ target: v3 }),
    getSnapshot: () => ({ sessions: [] }),
    async resolveHandoffSession() {
      await Promise.resolve();
      live = true;
      return "target-session";
    },
    async previewHandoffSharedCommit() {
      if (live) previews++;
      return v3.commit.commit;
    }
  };
  await prepareDesktopHandoff(newConversation, { service });
  assert.equal(previews, 1);
});

test("adding a group tab creates an empty session without synchronizing Git", async () => {
  const prepared = await prepareDesktopHandoff(
    {
      agentTargetId: "local:target",
      sourceAgentSessionId: "source",
      workspaceId: "ws",
      createNewHandoffSession: true,
      draftPrompt: ""
    },
    {
      service: {
        ...serviceFor({}),
        async resolveHandoffSession(request) {
          assert.ok(request.createRequestId);
          assert.equal(request.sourceAgentSessionId, "source");
          return "fresh";
        }
      },
      syncSharedCommit: async () => assert.fail("navigation must not sync Git")
    }
  );
  assert.equal(prepared.agentSessionId, "fresh");
  assert.equal(prepared.draftPrompt, "");
  assert.equal(prepared.draftQuote, undefined);
  assert.equal(prepared.sharedSnapshot, null);
});

const batch = {
  agentTargetId: "local:target",
  sourceAgentSessionId: "source",
  workspaceId: "workspace-1",
  createNewHandoffSession: true,
  handoffBatchRequestId: "batch-1",
  draftPrompt: "",
  draftQuotes: ["beta", "gamma"].map((id) => ({
    ...quote,
    id,
    sessionReference: true as const,
    handoffBatchId: "batch-1",
    source: {
      agentSessionId: id,
      agentLabel: "Source",
      title: "Same title",
      workspaceId: "workspace-1"
    }
  }))
};

function batchClient({
  removed,
  unsupported
}: { removed?: string; unsupported?: boolean } = {}): Parameters<
  typeof validateDesktopHandoffBatch
>[0] {
  return {
    async listAgentTargets() {
      return {
        targets: unsupported
          ? []
          : [
              {
                id: batch.agentTargetId,
                enabled: true,
                provider: "codex",
                launchRef: { type: "builtin_local", provider: "codex" },
                name: "Target",
                source: "system",
                sortOrder: 0,
                createdAtUnixMs: 1,
                updatedAtUnixMs: 1
              }
            ]
      };
    },
    async getWorkspaceAgentSession(_workspaceId, agentSessionId) {
      if (agentSessionId === removed) throw new Error("session removed");
      return {
        session: {
          id: agentSessionId,
          agentTargetId: batch.agentTargetId,
          visible: true,
          handoffGroupId: "group"
        }
      } as WorkspaceAgentSessionDetailResponse;
    },
    async listAgentSessionHandoffDestinations() {
      return ["source", "beta", "gamma"].map((agentSessionId, ordinal) => ({
        agentSessionId,
        agentTargetId: batch.agentTargetId,
        title: "Same title",
        ordinal
      }));
    },
    async listWorkspaceAgentSessionMessages() {
      return assert.fail("session batch should not read message bodies");
    }
  };
}

const userMessageId = "client-submit:user:constraint";
const assistantMessageId = "final-reply";
const messageBatch = {
  ...batch,
  draftQuotes: [
    { turnId: "turn-1", messageId: userMessageId, author: "user" as const },
    {
      turnId: "turn-3",
      messageId: assistantMessageId,
      author: "assistant" as const
    }
  ].map((replyReference) => ({
    ...quote,
    id: replyReference.messageId,
    handoffBatchId: batch.handoffBatchRequestId,
    source: {
      ...batch.draftQuotes[0]!.source,
      agentSessionId: batch.sourceAgentSessionId
    },
    replyReference
  }))
};

function messageBatchClient(
  readIds: string[],
  missingId?: string
): ReturnType<typeof batchClient> {
  return {
    ...batchClient(),
    async listAgentSessionHandoffDestinations() {
      return assert.fail(
        "message preflight must not substitute map members for messages"
      );
    },
    async listWorkspaceAgentSessionMessages(workspaceId, sessionId, query) {
      const reference = messageBatch.draftQuotes.find(
        (entry) => entry.replyReference.messageId === query?.messageId
      )?.replyReference;
      assert.ok(reference);
      assert.equal(workspaceId, batch.workspaceId);
      assert.equal(sessionId, batch.sourceAgentSessionId);
      assert.deepEqual(query, {
        turnId: reference.turnId,
        messageId: reference.messageId,
        messageAuthor: reference.author,
        limit: 1
      });
      readIds.push(reference.messageId);
      return {
        agentSessionId: sessionId,
        hasMore: false,
        latestVersion: 2,
        messages:
          reference.messageId === missingId
            ? []
            : [
                {
                  agentSessionId: sessionId,
                  messageId: reference.messageId,
                  turnId: reference.turnId,
                  role: reference.author,
                  kind: "text",
                  status: "completed",
                  sequence: readIds.length,
                  version: readIds.length,
                  occurredAtUnixMs: readIds.length
                }
              ]
      };
    }
  };
}

test("message batch resolves a draft only after validating each exact author and locator", async () => {
  const readIds: string[] = [];
  const prepared = await prepareDesktopHandoff(messageBatch, {
    ...baseDependencies,
    service: {
      ...serviceFor({}),
      async resolveHandoffSession(request) {
        assert.deepEqual(readIds, [userMessageId, assistantMessageId]);
        assert.equal(
          request.createRequestId,
          messageBatch.handoffBatchRequestId
        );
        return "target-session";
      }
    },
    validateBatch: (input) =>
      validateDesktopHandoffBatch(messageBatchClient(readIds), input)
  });
  assert.equal(prepared.agentSessionId, "target-session");
  assert.equal(prepared.draftPrompt, "");
  assert.deepEqual(prepared.draftQuotes, messageBatch.draftQuotes);
});

test("a missing second message rejects the batch before reserving a destination or syncing shared context", async () => {
  const readIds: string[] = [];
  await assert.rejects(
    prepareDesktopHandoff(messageBatch, {
      service: {
        ...serviceFor({}),
        async resolveHandoffSession() {
          return assert.fail(
            "partial reference batch must not reserve a destination"
          );
        }
      },
      syncSharedCommit: async () =>
        assert.fail("partial reference batch must not sync context"),
      validateBatch: (input) =>
        validateDesktopHandoffBatch(
          messageBatchClient(readIds, assistantMessageId),
          input
        )
    }),
    (error) => error instanceof DesktopHandoffReferenceError && error.item === 2
  );
  assert.deepEqual(readIds, [userMessageId, assistantMessageId]);
});

test("uses a checked map member to resolve the unchecked active session as an existing destination", async () => {
  const destinationSessionId = batch.sourceAgentSessionId;
  let resolvedFrom: string | undefined;
  let sharedFrom: string | undefined;
  const prepared = await prepareDesktopHandoff(
    { ...batch, createNewHandoffSession: false, destinationSessionId },
    {
      ...baseDependencies,
      validateBatch: (input) =>
        validateDesktopHandoffBatch(batchClient(), input),
      service: {
        ...serviceFor({}),
        async resolveHandoffSession(request) {
          const resolved = await resolveDesktopAgentHandoffSession(
            {
              async reserve(workspaceId, sourceSessionId, targetId, choice) {
                assert.equal(workspaceId, batch.workspaceId);
                assert.equal(targetId, batch.agentTargetId);
                assert.equal(
                  choice?.destinationSessionId,
                  destinationSessionId
                );
                assert.equal(choice?.createRequestId, undefined);
                resolvedFrom = sourceSessionId;
                return destinationSessionId;
              },
              async getSession(_workspaceId, agentSessionId) {
                return {
                  agentSessionId,
                  agentTargetId: batch.agentTargetId,
                  cwd: ""
                };
              },
              async createSession() {
                return assert.fail(
                  "an existing map destination must not start a session"
                );
              }
            },
            request
          );
          return resolved.agentSessionId;
        },
        async getHandoffShared(
          _workspaceId,
          sourceSessionId,
          _signal,
          targetSessionId
        ) {
          assert.equal(targetSessionId, destinationSessionId);
          sharedFrom = sourceSessionId;
          return v3;
        }
      }
    }
  );
  assert.equal(resolvedFrom, batch.draftQuotes[0]!.source.agentSessionId);
  assert.equal(sharedFrom, batch.sourceAgentSessionId);
  assert.equal(prepared.agentSessionId, destinationSessionId);
  assert.deepEqual(prepared.draftQuotes, batch.draftQuotes);
});

test("rejects a removed source or an unsupported target before reserving a batch destination", async () => {
  for (const options of [{ removed: "gamma" }, { unsupported: true }]) {
    await assert.rejects(
      prepareDesktopHandoff(batch, {
        ...baseDependencies,
        service: {
          ...serviceFor({}),
          async resolveHandoffSession() {
            return assert.fail(
              "an incomplete batch must not reserve a destination"
            );
          }
        },
        validateBatch: (input) =>
          validateDesktopHandoffBatch(batchClient(options), input)
      }),
      (error) =>
        options.unsupported
          ? error instanceof DesktopHandoffTargetCapabilityError
          : error instanceof DesktopHandoffReferenceError && error.item === 2
    );
  }
});

test("a changed source selection during preflight cannot reserve a destination", async () => {
  let sourceCurrent = true;
  await assert.rejects(
    prepareDesktopHandoff(
      { ...batch, isHandoffSourceCurrent: () => sourceCurrent },
      {
        ...baseDependencies,
        service: {
          ...serviceFor({}),
          async resolveHandoffSession() {
            return assert.fail("stale selection cannot reserve a destination");
          }
        },
        validateBatch: async (input) => {
          await validateDesktopHandoffBatch(batchClient(), input);
          sourceCurrent = false;
        }
      }
    ),
    DesktopHandoffReferenceError
  );
});

test("retrying a batch uses the original reservation and resolves shared context once on success", async () => {
  const reservationIds = new Set<string>();
  let lost = true;
  let syncs = 0;
  const dependencies = {
    service: {
      ...serviceFor({}),
      async resolveHandoffSession(request: { createRequestId?: string }) {
        assert.ok(request.createRequestId);
        reservationIds.add(request.createRequestId);
        if (lost) {
          lost = false;
          throw new Error("response lost after reservation");
        }
        return "target-session";
      }
    },
    validateBatch: (input: Parameters<typeof validateDesktopHandoffBatch>[1]) =>
      validateDesktopHandoffBatch(batchClient(), input),
    syncSharedCommit: async () => {
      syncs++;
      return { status: "unchanged" as const, snapshot: v3 };
    }
  };
  await assert.rejects(
    prepareDesktopHandoff(batch, dependencies),
    /response lost/
  );
  const prepared = await prepareDesktopHandoff(batch, dependencies);
  assert.deepEqual([...reservationIds], ["batch-1"]);
  assert.equal(syncs, 1);
  assert.equal(prepared.agentSessionId, "target-session");
  assert.deepEqual(prepared.draftQuotes, batch.draftQuotes);
});
