import assert from "node:assert/strict";
import test from "node:test";
import {
  createReactRootErrorLogger,
  createRenderStormTracker
} from "./reactDiagnostics.ts";

test("react root error logger prints crash diagnostics without filtering by message", () => {
  const calls: Array<{ method: string; args: unknown[] }> = [];
  const diagnostics: unknown[] = [];
  const logger = createReactRootErrorLogger({
    captureOwnerStack: () => "\n    at Owner",
    getRecentInteractions: () => [
      { ageMs: 35, area: "conversation-rail", type: "focusin" }
    ],
    console: {
      error: (...args: unknown[]) => calls.push({ method: "error", args }),
      groupCollapsed: (...args: unknown[]) =>
        calls.push({ method: "groupCollapsed", args }),
      groupEnd: () => calls.push({ method: "groupEnd", args: [] }),
      info: (...args: unknown[]) => calls.push({ method: "info", args }),
      warn: (...args: unknown[]) => calls.push({ method: "warn", args })
    },
    logRendererDiagnostic(input) {
      diagnostics.push(input);
    }
  });

  const error = new Error("ordinary crash");
  logger("caught", error, {
    boundary: "AgentGUIConversationRailRenderBoundary",
    componentStack: "\n    at Problem",
    recoveryDiagnostics: {
      railBoundaryCommits: 3,
      railBoundaryCommitWindowMs: 100
    }
  });

  assert.deepEqual(
    calls.map((call) => call.method),
    ["groupCollapsed", "error", "info", "info", "groupEnd"]
  );
  assert.match(String(calls[0]?.args[0]), /\[tutti:react:caught\]/u);
  assert.equal(calls[1]?.args[0], error);
  assert.match(String(calls[2]?.args[0]), /componentStack/u);
  assert.match(String(calls[3]?.args[0]), /ownerStack/u);
  assert.deepEqual(diagnostics, [
    {
      details: {
        boundary: "AgentGUIConversationRailRenderBoundary",
        componentStack: "at Problem",
        message: "ordinary crash",
        name: "Error",
        ownerStack: "at Owner",
        recentInteractions: [
          { ageMs: 35, area: "conversation-rail", type: "focusin" }
        ],
        recoveryDiagnostics: {
          railBoundaryCommits: 3,
          railBoundaryCommitWindowMs: 100
        },
        stack: error.stack
      },
      event: "react.caught",
      level: "error",
      source: "react-diagnostics"
    }
  ]);
});

test("render storm tracker logs recent commits when a subtree exceeds the threshold", () => {
  const calls: Array<{ method: string; args: unknown[] }> = [];
  const diagnostics: unknown[] = [];
  const tracker = createRenderStormTracker({
    captureStack: () => "Error\n    at render storm",
    console: {
      error: (...args: unknown[]) => calls.push({ method: "error", args }),
      groupCollapsed: (...args: unknown[]) =>
        calls.push({ method: "groupCollapsed", args }),
      groupEnd: () => calls.push({ method: "groupEnd", args: [] }),
      info: (...args: unknown[]) => calls.push({ method: "info", args }),
      warn: (...args: unknown[]) => calls.push({ method: "warn", args })
    },
    logRendererDiagnostic(input) {
      diagnostics.push(input);
    },
    threshold: 3,
    windowMs: 1000
  });

  tracker.record({
    actualDuration: 1,
    baseDuration: 2,
    commitTime: 10,
    id: "RendererApp",
    phase: "update",
    startTime: 9
  });
  tracker.record({
    actualDuration: 1,
    baseDuration: 2,
    commitTime: 20,
    id: "RendererApp",
    phase: "update",
    startTime: 19
  });
  tracker.record({
    actualDuration: 1,
    baseDuration: 2,
    commitTime: 30,
    id: "RendererApp",
    phase: "update",
    startTime: 29
  });

  assert.equal(calls[0]?.method, "groupCollapsed");
  assert.match(String(calls[0]?.args[0]), /render storm/u);
  assert.equal(
    calls.some((call) => call.args.includes("recent commits")),
    true
  );
  assert.equal(
    calls.some((call) => String(call.args[0]).includes("stack")),
    true
  );
  assert.equal(diagnostics.length, 1);
  assert.deepEqual(diagnostics[0], {
    details: {
      commitCount: 3,
      latestCommit: {
        actualDuration: 1,
        baseDuration: 2,
        commitTime: 30,
        phase: "update",
        startTime: 29
      },
      recentCommits: [
        {
          actualDuration: 1,
          baseDuration: 2,
          commitTime: 10,
          phase: "update",
          startTime: 9
        },
        {
          actualDuration: 1,
          baseDuration: 2,
          commitTime: 20,
          phase: "update",
          startTime: 19
        },
        {
          actualDuration: 1,
          baseDuration: 2,
          commitTime: 30,
          phase: "update",
          startTime: 29
        }
      ],
      stack: "Error\n    at render storm",
      windowMs: 1000
    },
    event: "react.render_storm",
    level: "warn",
    source: "react-diagnostics"
  });
});
