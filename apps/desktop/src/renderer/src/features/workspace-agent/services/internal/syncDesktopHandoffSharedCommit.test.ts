import assert from "node:assert/strict";
import test from "node:test";
import type {
  HandoffCommit,
  HandoffSharedSnapshot
} from "@tutti-os/client-tuttid-ts";
import { syncDesktopHandoffSharedCommit } from "./syncDesktopHandoffSharedCommit.ts";

const commit: HandoffCommit = {
  repository: "C:/repo",
  branch: "main",
  sha: "abc123"
};

function snapshot(
  current?: HandoffCommit,
  revision = 3,
  note = "existing note"
): HandoffSharedSnapshot {
  return current
    ? {
        sharedId: "shared-1",
        commit: {
          commit: current,
          note,
          revision,
          sourceSessionId: "s",
          updatedAtUnixMs: 1
        }
      }
    : { sharedId: "shared-1" };
}

function serviceFor(input: {
  current?: HandoffCommit;
  preview?: () => Promise<HandoffCommit>;
}) {
  const recordCalls: unknown[][] = [];
  return {
    recordCalls,
    service: {
      getHandoffShared: async () => snapshot(input.current),
      previewHandoffSharedCommit: input.preview ?? (async () => commit),
      recordHandoffSharedCommit: async (...args: unknown[]) => {
        recordCalls.push(args);
        return snapshot(commit, 4);
      }
    }
  };
}

test("tracked changes advance the snapshot even when HEAD stays put", async () => {
  const preview = { ...commit, fileChanges: 'Uncommitted: M "index.ts"' };
  const { recordCalls, service } = serviceFor({
    current: commit,
    preview: async () => preview
  });
  await syncDesktopHandoffSharedCommit({
    workspaceId: "workspace-1",
    sourceAgentSessionId: "session-1",
    service,
    broadcast: () => {}
  });
  assert.equal(recordCalls.length, 1);
  assert.deepEqual(recordCalls[0]?.[2], {
    commit: preview,
    expectedRevision: 3,
    note: "existing note"
  });
});

test("sync records a changed repository, branch, or commit and keeps the note", async () => {
  const { recordCalls, service } = serviceFor({
    current: { ...commit, branch: "old-branch", sha: "old-sha" }
  });
  const broadcasts: unknown[] = [];

  const result = await syncDesktopHandoffSharedCommit({
    workspaceId: "workspace-1",
    sourceAgentSessionId: "session-1",
    service,
    broadcast: (message) => broadcasts.push(message)
  });
  assert.equal(result.status, "updated");
  assert.equal(result.snapshot?.commit?.revision, 4);
  assert.equal(recordCalls.length, 1);
  assert.deepEqual(recordCalls[0]?.slice(0, 3), [
    "workspace-1",
    "session-1",
    { commit, expectedRevision: 3, note: "existing note" }
  ]);
  assert.deepEqual(broadcasts, [null]);
});

test("sync does not write or advance the revision when the commit is unchanged", async () => {
  const { recordCalls, service } = serviceFor({ current: commit });
  let broadcasts = 0;

  const result = await syncDesktopHandoffSharedCommit({
    workspaceId: "workspace-1",
    sourceAgentSessionId: "session-1",
    service,
    broadcast: () => {
      broadcasts += 1;
    }
  });
  assert.equal(result.status, "unchanged");
  assert.equal(result.snapshot.commit?.revision, 3);
  assert.equal(recordCalls.length, 0);
  assert.equal(broadcasts, 0);
});

test("sync records the first snapshot when no commit exists yet", async () => {
  const { recordCalls, service } = serviceFor({ current: undefined });

  const result = await syncDesktopHandoffSharedCommit({
    workspaceId: "workspace-1",
    sourceAgentSessionId: "session-1",
    service,
    broadcast: () => {}
  });
  assert.equal(result.status, "updated");
  assert.equal(result.snapshot?.commit?.revision, 4);
  assert.deepEqual(recordCalls[0]?.slice(0, 3), [
    "workspace-1",
    "session-1",
    { commit, expectedRevision: 0 }
  ]);
});

test("sync re-reads after a failed write and returns the newer group snapshot", async () => {
  let reads = 0;
  const service = {
    getHandoffShared: async () => {
      reads += 1;
      return snapshot(
        reads === 1 ? { ...commit, sha: "old" } : { ...commit, sha: "new-sha" },
        4
      );
    },
    previewHandoffSharedCommit: async () => commit,
    recordHandoffSharedCommit: async () => {
      throw new Error("write response lost");
    }
  };

  const result = await syncDesktopHandoffSharedCommit({
    workspaceId: "workspace-1",
    sourceAgentSessionId: "session-1",
    service,
    broadcast: () => {}
  });

  assert.equal(result.status, "skipped");
  assert.equal(result.snapshot?.commit?.revision, 4);
  assert.equal(result.snapshot?.commit?.commit.sha, "new-sha");
});

test("sync stays unknown when the write and the re-read both fail", async () => {
  let reads = 0;
  const service = {
    getHandoffShared: async () => {
      reads += 1;
      if (reads === 1) return snapshot({ ...commit, sha: "old" }, 3);
      throw new Error("re-read failed");
    },
    previewHandoffSharedCommit: async () => commit,
    recordHandoffSharedCommit: async () => {
      throw new Error("write conflict");
    }
  };

  const result = await syncDesktopHandoffSharedCommit({
    workspaceId: "workspace-1",
    sourceAgentSessionId: "session-1",
    service,
    broadcast: () => {}
  });

  assert.deepEqual(result, { status: "skipped" });
});

for (const [label, preview] of [
  [
    "non-Git or unavailable commit",
    async () => Promise.reject(new Error("handoff_commit_unavailable"))
  ],
  [
    "conflict",
    async () =>
      Promise.reject(Object.assign(new Error("conflict"), { statusCode: 409 }))
  ]
] as const) {
  test(`sync silently skips ${label}`, async () => {
    const { recordCalls, service } = serviceFor({
      current: { ...commit, sha: "old" },
      preview
    });

    const result = await syncDesktopHandoffSharedCommit({
      workspaceId: "workspace-1",
      sourceAgentSessionId: "session-1",
      service,
      broadcast: () => {}
    });
    assert.equal(result.status, "skipped");
    assert.equal(result.snapshot?.commit?.revision, 3);
    assert.equal(recordCalls.length, 0);
  });
}

test("sync silently skips a preview that never settles", async () => {
  const { recordCalls, service } = serviceFor({
    current: commit,
    preview: () => new Promise<HandoffCommit>(() => {})
  });

  const result = await syncDesktopHandoffSharedCommit({
    workspaceId: "workspace-1",
    sourceAgentSessionId: "session-1",
    service,
    timeoutMs: 5,
    broadcast: () => {}
  });
  assert.equal(result.status, "skipped");
  assert.equal(result.snapshot?.commit?.revision, 3);
  assert.equal(recordCalls.length, 0);
});
