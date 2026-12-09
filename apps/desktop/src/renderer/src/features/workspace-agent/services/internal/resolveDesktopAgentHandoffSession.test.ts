import assert from "node:assert/strict";
import test from "node:test";
import { resolveDesktopAgentHandoffSession } from "./resolveDesktopAgentHandoffSession.ts";

const request = {
  workspaceId: "workspace",
  sourceAgentSessionId: "source",
  agentTargetId: "local:codex",
  userProjectPath: "C:/Users/test/SMARTLM"
};

const missingSession = {
  code: "workspace_not_found",
  reason: "workspace_agent_session_not_found",
  message: "missing session"
};

test("a handoff creates an empty paired session once and keeps the source checkout", async () => {
  const calls: unknown[] = [];
  const target = {
    agentSessionId: "paired",
    agentTargetId: "local:codex",
    cwd: "C:/Users/test/SMARTLM-worktree"
  };
  let paired = false;
  const deps: Parameters<typeof resolveDesktopAgentHandoffSession>[0] = {
    reserve: async () => "paired",
    async getSession(_workspaceId, id) {
      if (id === "source") {
        return {
          agentSessionId: "source",
          agentTargetId: "extension:dsh",
          cwd: "C:/Users/test/SMARTLM-worktree",
          railSectionKey: "project:smartlm"
        };
      }
      if (!paired) throw missingSession;
      return target;
    },
    async createSession(input) {
      calls.push(input);
      paired = true;
      return target;
    }
  };

  assert.equal(await resolveDesktopAgentHandoffSession(deps, request), target);
  assert.equal(await resolveDesktopAgentHandoffSession(deps, request), target);
  assert.equal(calls.length, 1);
  assert.deepEqual(calls[0], {
    workspaceId: "workspace",
    agentSessionId: "paired",
    agentTargetId: "local:codex",
    clientSubmitId: (calls[0] as { clientSubmitId: string }).clientSubmitId,
    cwd: "C:/Users/test/SMARTLM-worktree",
    railPlacement: {
      version: 1,
      kind: "project",
      sectionKey: "project:smartlm",
      projectPath: "C:/Users/test/SMARTLM"
    }
  });
});

test("a handoff propagates a failed session lookup instead of creating a replacement", async () => {
  const error = new Error("unavailable");
  await assert.rejects(
    resolveDesktopAgentHandoffSession(
      {
        reserve: async () => "paired",
        getSession: async () => {
          throw error;
        },
        createSession: async () =>
          assert.fail("must not create after a transport error")
      },
      request
    ),
    error
  );
});

test("a handoff inherits a non-empty source session title on creation", async () => {
  const calls: unknown[] = [];
  const target = {
    agentSessionId: "paired",
    agentTargetId: "local:codex",
    cwd: "C:/Users/test/SMARTLM-worktree",
    title: "Refactor auth flow"
  };
  await resolveDesktopAgentHandoffSession(
    {
      reserve: async () => "paired",
      async getSession(_workspaceId, id) {
        if (id === "source") {
          return {
            agentSessionId: "source",
            agentTargetId: "extension:dsh",
            cwd: "C:/Users/test/SMARTLM-worktree",
            railSectionKey: "project:smartlm",
            title: "  Refactor auth flow  "
          };
        }
        throw missingSession;
      },
      async createSession(input) {
        calls.push(input);
        return target;
      }
    },
    request
  );
  assert.equal(calls.length, 1);
  assert.equal((calls[0] as { title?: string }).title, "Refactor auth flow");
});

test("choosing a Handoff session rejects a different session of the same Agent", async () => {
  await assert.rejects(
    resolveDesktopAgentHandoffSession(
      {
        reserve: async () => "older-pair",
        getSession: async (_workspaceId, id) => ({
          agentSessionId: id,
          agentTargetId: "local:codex",
          cwd: ""
        }),
        createSession: async () => assert.fail("must not create a replacement")
      },
      { ...request, destinationSessionId: "selected-pair" }
    ),
    /Selected Handoff session is unavailable/
  );
});
