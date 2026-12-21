import assert from "node:assert/strict";
import test from "node:test";
import {
  DesktopHandoffReferenceError,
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
