import assert from "node:assert/strict";
import { test } from "node:test";
import { normalizeAgentActivitySession } from "../sessionNormalization.ts";
import type { AgentActivitySessionSettings } from "../types.ts";
import { createAgentSessionEngine } from "./createAgentSessionEngine.ts";
import { selectEngineSessionSettingsUpdate } from "./sessionLifecycle.selectors.ts";
import { createTestEngineCommandPort } from "./testEngineCommandPort.ts";
import type { EngineExternalCommand, EngineScheduler } from "./types.ts";

function createHarness() {
  let nowUnixMs = 100;
  let taskSequence = 0;
  const commands: EngineExternalCommand[] = [];
  const settlers = new Map<string, (value: unknown) => void>();
  const scheduled: Array<{
    atUnixMs: number;
    canceled: boolean;
    run(): void;
    sequence: number;
  }> = [];
  const commandPort = createTestEngineCommandPort((command) => {
    commands.push(command);
    return new Promise((resolve) => {
      settlers.set(command.commandId, resolve);
    });
  });
  const scheduler: EngineScheduler = {
    schedule(delayMs, run) {
      const task = {
        atUnixMs: nowUnixMs + delayMs,
        canceled: false,
        run,
        sequence: taskSequence++
      };
      scheduled.push(task);
      return {
        cancel() {
          task.canceled = true;
        }
      };
    }
  };
  const engine = createAgentSessionEngine({
    clock: { nowUnixMs: () => nowUnixMs },
    commandPort,
    identity: { origin: "test", workspaceId: "workspace-1" },
    scheduler
  });
  engine.dispatch({
    sessions: [session()],
    type: "session/snapshotReceived"
  });
  const resolve = (commandId: string, value: unknown) => {
    settlers.get(commandId)?.(value);
    settlers.delete(commandId);
  };
  return {
    advance(ms: number) {
      nowUnixMs += ms;
      for (;;) {
        const due = scheduled
          .filter((task) => !task.canceled && task.atUnixMs <= nowUnixMs)
          .sort(
            (left, right) =>
              left.atUnixMs - right.atUnixMs || left.sequence - right.sequence
          )[0];
        if (!due) return;
        due.canceled = true;
        due.run();
      }
    },
    commands,
    engine,
    resolve,
    succeed(commandId: string, settings: AgentActivitySessionSettings) {
      resolve(commandId, {
        agentSessionId: "session-1",
        session: session(settings)
      });
    }
  };
}

test("semantic settings update owns command identity, scope, and timeout", async () => {
  const harness = createHarness();

  harness.engine.updateSessionSettings({
    agentSessionId: " session-1 ",
    settings: { planMode: true }
  });

  assert.deepEqual(harness.commands, [
    {
      agentSessionId: "session-1",
      commandId: "settings:100:1",
      correlationId: "session-1",
      settings: { planMode: true },
      timeoutMs: 30_000,
      type: "session/updateSettings",
      workspaceId: "workspace-1"
    }
  ]);

  harness.succeed("settings:100:1", { planMode: true });
  await flushMicrotasks();

  assert.equal(
    selectEngineSessionSettingsUpdate(harness.engine.getSnapshot(), "session-1")
      ?.status,
    "idle"
  );
});

test("reasoning update waits for the submitted turn before starting its timeout", async () => {
  const harness = createHarness();
  const { engine, commands } = harness;
  engine.submitPrompt({
    agentSessionId: "session-1",
    clientSubmitId: "submit-1",
    content: [{ text: "Give a detailed answer", type: "text" }]
  });
  assert.equal(commands[0]?.type, "queue/sendPrompt");

  // No runtime Turn has been observed yet, but the send owns admission.
  engine.updateSessionSettings({
    agentSessionId: "session-1",
    settings: { reasoningEffort: "medium" }
  });
  assert.equal(commands.length, 1, "settings must not race prompt admission");

  const queued = engine.submitPrompt({
    agentSessionId: "session-1",
    clientSubmitId: "submit-next",
    content: [{ text: "Follow up in the new reasoning mode", type: "text" }]
  });
  assert.equal(queued.queued, true);

  const running = {
    agentSessionId: "session-1",
    turnId: "turn-1",
    phase: "running" as const,
    origin: "user_prompt" as const,
    startedAtUnixMs: 100,
    updatedAtUnixMs: 101
  };
  const acceptedSession = {
    ...session({ reasoningEffort: "high" }),
    activeTurnId: running.turnId,
    updatedAtUnixMs: 101
  };
  harness.resolve(commands[0]!.commandId, {
    agentSessionId: "session-1",
    accepted: true,
    turnId: running.turnId,
    session: acceptedSession,
    turn: running
  });
  await flushMicrotasks();
  engine.dispatch({ type: "turn/upserted", turn: running });
  harness.advance(31_000);
  assert.equal(
    commands.filter((command) => command.type === "session/updateSettings")
      .length,
    0
  );

  engine.dispatch({
    type: "turn/upserted",
    turn: {
      ...running,
      phase: "settled",
      outcome: "completed",
      updatedAtUnixMs: 31101
    }
  });
  const settings = commands.find(
    (command) => command.type === "session/updateSettings"
  );
  assert.ok(
    settings,
    "settling the current turn resumes the deferred settings"
  );
  assert.deepEqual(settings.settings, { reasoningEffort: "medium" });
  assert.equal(
    commands.filter((command) => command.type === "queue/sendPrompt").length,
    1
  );
  harness.succeed(settings.commandId, { reasoningEffort: "medium" });
  await flushMicrotasks();
  assert.equal(
    selectEngineSessionSettingsUpdate(engine.getSnapshot(), "session-1")
      ?.status,
    "idle"
  );
  assert.equal(
    commands.filter((command) => command.type === "queue/sendPrompt").length,
    2
  );
});

test("semantic settings update treats a new user selection as the retry after unknown delivery", () => {
  const harness = createHarness();

  harness.engine.updateSessionSettings({
    agentSessionId: "session-1",
    settings: { planMode: true }
  });
  harness.advance(30_000);

  assert.equal(
    selectEngineSessionSettingsUpdate(harness.engine.getSnapshot(), "session-1")
      ?.status,
    "unknown"
  );

  harness.engine.updateSessionSettings({
    agentSessionId: "session-1",
    settings: { model: "model-2" }
  });

  assert.deepEqual(harness.commands[1], {
    agentSessionId: "session-1",
    commandId: "settings:30100:2",
    correlationId: "session-1",
    settings: { model: "model-2", planMode: true },
    timeoutMs: 30_000,
    type: "session/updateSettings",
    workspaceId: "workspace-1"
  });
});

function session(settings: AgentActivitySessionSettings = {}) {
  return normalizeAgentActivitySession({
    activeTurnId: null,
    agentSessionId: "session-1",
    cwd: "/workspace",
    latestTurnInteractions: [],
    pendingInteractions: [],
    provider: "codex",
    settings,
    title: "Session",
    workspaceId: "workspace-1"
  });
}

async function flushMicrotasks(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
}
