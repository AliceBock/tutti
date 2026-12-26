import { claudeModelRouting } from "./ccSwitchModels.ts";
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { isolateClaudeHome } from "./sessionRuntimeTestCommon.ts";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";
import type { Options } from "@anthropic-ai/claude-agent-sdk";
import { withSidecarEventSinkForTest } from "./eventSink.ts";
import { sidecarClaudeOptionsFromPayload } from "./options.ts";
import { SessionRuntime } from "./sessionRuntime.ts";
import { waitForEvent } from "./sessionRuntimeTestQueries.nested.ts";

const deep = "cc-switch/deepseek::flash";
const cloud = "cc-switch/ollama::flash";
test("Claude session routes identical model IDs independently and fails closed after revocation", async (t) => {
  const home = mkdtempSync(join(tmpdir(), "claude-routes-"));
  isolateClaudeHome(t, home);
  mkdirSync(join(home, ".cc-switch"));
  const db = new DatabaseSync(join(home, ".cc-switch", "cc-switch.db"));
  const events: Array<{ type: string; payload?: Record<string, unknown> }> = [];
  const restore = withSidecarEventSinkForTest((event) => events.push(event));
  t.after(() => {
    restore();
    db.close();
    rmSync(home, { recursive: true, force: true });
  });
  db.exec(
    "CREATE TABLE providers(id TEXT,name TEXT,app_type TEXT,settings_config TEXT)"
  );
  function add(
    id: string,
    name: string,
    url: string,
    auth: Record<string, string>
  ) {
    db.prepare("insert into providers values (?,?, 'claude',?)").run(
      id,
      name,
      JSON.stringify({
        env: {
          ANTHROPIC_BASE_URL: url,
          ANTHROPIC_MODEL: "flash",
          ANTHROPIC_DEFAULT_SONNET_MODEL: "flash",
          ...auth,
          IGNORED_SECRET: "never-copy"
        }
      })
    );
  }
  add("deepseek", "DeepSeek", "https://api.deepseek.com/anthropic", {
    ANTHROPIC_AUTH_TOKEN: "secret-a",
    ANTHROPIC_DEFAULT_OPUS_MODEL: "pro"
  });
  add("ollama", "Ollama Cloud", "https://ollama.com", {
    ANTHROPIC_API_KEY: "secret-b"
  });
  add("custom-1", "Custom", "https://gateway.example/api", {
    ANTHROPIC_AUTH_TOKEN: "secret-c"
  });
  const calls: Options[] = [];
  function open(id: string, model: string, resume = false) {
    const session = new SessionRuntime(
      id,
      home,
      {
        ANTHROPIC_API_KEY: "old-key",
        CLAUDE_CODE_OAUTH_TOKEN: "old-oauth",
        ANTHROPIC_CUSTOM_HEADERS: "old-header",
        ANTHROPIC_DEFAULT_OPUS_MODEL: "old-model"
      },
      resume,
      false,
      {
        model,
        permissionModeId: "default",
        planMode: false,
        effort: "",
        speed: ""
      },
      sidecarClaudeOptionsFromPayload({
        extraArgs: { model, "debug-to-stderr": null }
      }),
      undefined,
      ({ prompt, options }) => {
        calls.push(options!);
        return {
          initializationResult: async () => ({
            models: [{ value: "default", displayName: "Default" }]
          }),
          async *[Symbol.asyncIterator]() {
            for await (const message of prompt) {
              yield {
                ...message,
                type: "user",
                parent_tool_use_id: null
              } as never;
              yield { type: "result", subtype: "success" } as never;
            }
          },
          close() {}
        };
      }
    );
    t.after(() => session.close());
    return session;
  }
  const a = open("a", deep);
  await a.start();
  const state = JSON.stringify(events);
  assert.ok(
    state.includes("flash (DeepSeek)") &&
      state.includes("flash (Ollama Cloud)") &&
      state.includes("pro (DeepSeek)")
  );
  assert.doesNotMatch(state, /secret-|never-copy/);
  const first = calls[0]!;
  assert.equal(first.model, "flash");
  assert.equal(first.env?.CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST, "1");
  assert.equal(first.extraArgs?.model, undefined);
  assert.equal(first.env?.ANTHROPIC_AUTH_TOKEN, "secret-a");
  assert.equal(first.env?.ANTHROPIC_API_KEY, undefined);
  assert.equal(first.env?.CLAUDE_CODE_OAUTH_TOKEN, undefined);
  assert.equal(first.env?.ANTHROPIC_CUSTOM_HEADERS, undefined);
  assert.equal(first.env?.IGNORED_SECRET, undefined);
  await a.applySettings({ model: cloud });
  a.exec("one", "local");
  await assert.rejects(a.applySettings({ model: deep }), /busy/);
  await waitForEvent(events, "turn_completed");
  const second = calls[1]!;
  assert.equal(second.sessionId, "a");
  assert.equal(second.env?.ANTHROPIC_BASE_URL, "https://ollama.com");
  assert.equal(second.env?.ANTHROPIC_API_KEY, "secret-b");
  assert.equal(second.env?.ANTHROPIC_AUTH_TOKEN, undefined);
  assert.equal(second.env?.ANTHROPIC_DEFAULT_OPUS_MODEL, undefined);
  const b = open("b", deep, true);
  await b.start();
  assert.equal(calls[2]?.resume, "b");
  assert.equal(
    calls[2]?.env?.ANTHROPIC_BASE_URL,
    "https://api.deepseek.com/anthropic"
  );
  await assert.rejects(
    a.applySettings({ model: "cc-switch/ollama::missing" }),
    /unavailable/
  );
  await a.applySettings({ model: "cc-switch/deepseek::pro" });
  events.length = 0;
  a.exec("two", "local");
  await waitForEvent(events, "turn_completed");
  assert.equal(calls[3]?.resume, "a");
  assert.equal(calls[3]?.model, "pro");
  db.exec("delete from providers where id='deepseek'");
  events.length = 0;
  a.exec("three", "local");
  await waitForEvent(events, "turn_failed");
  assert.equal(calls.length, 4);
  await a.applySettings({ model: "default" });
  events.length = 0;
  a.exec("four", "local");
  await waitForEvent(events, "turn_completed");
  assert.equal(calls[4]?.env?.ANTHROPIC_API_KEY, "old-key");
  assert.equal(calls[4]?.extraArgs?.model, undefined);
  const custom = open("custom", "cc-switch/custom-1::flash");
  await custom.start();
  assert.match(JSON.stringify(events), /flash \(Custom\)/);
  assert.equal(
    calls[5]?.env?.ANTHROPIC_BASE_URL,
    "https://gateway.example/api"
  );
  assert.equal(calls[5]?.env?.ANTHROPIC_AUTH_TOKEN, "secret-c");
  assert.equal(calls[5]?.model, "flash");
  db.exec("delete from providers");
  add("ollama", "Ollama Cloud", "https://ollama.com.example.org", {
    ANTHROPIC_API_KEY: "secret-b"
  });
  await assert.rejects(open("c", cloud).start(), /unavailable/);
  assert.equal(calls.length, 6);
});

test("CC Switch discovers compatible Claude profiles, resolves Default and isolates custom routes", (t) => {
  const home = mkdtempSync(join(tmpdir(), "claude-catalog-"));
  isolateClaudeHome(t, home);
  mkdirSync(join(home, ".cc-switch"));
  const db = new DatabaseSync(join(home, ".cc-switch", "cc-switch.db"));
  t.after(() => {
    db.close();
    rmSync(home, { recursive: true, force: true });
  });
  db.exec(
    "CREATE TABLE providers(id TEXT,name TEXT,app_type TEXT,settings_config TEXT,meta TEXT)"
  );
  const model = "deepseek-v4.1-flash-1214";
  const url = "https://amr-link.open-design.ai";
  const id = "11111111-2222-4333-8444-555555555555";
  const route = "cc-switch/" + id + "::" + model;
  function add(
    key: string,
    name: string,
    endpoint: string,
    token = "test-key",
    format = "anthropic",
    app = "claude"
  ) {
    db.prepare("INSERT INTO providers VALUES(?,?,?,?,?)").run(
      key,
      name,
      app,
      JSON.stringify({
        env: {
          ANTHROPIC_BASE_URL: endpoint,
          ANTHROPIC_MODEL: model,
          ANTHROPIC_AUTH_TOKEN: token,
          NODE_OPTIONS: "never-copy"
        }
      }),
      JSON.stringify({ apiFormat: format })
    );
  }
  add(id, "OpenDesign", url + "/");
  add("other", "Other", "https://other.example/anthropic");
  add("missing", "Missing", url, "");
  add("other-app", "Other app", url, "test", "anthropic", "codex");
  add("chat", "Chat", url, "test", "openai_chat");
  add("invalid", "Invalid", "https://user:pass@bad.example");
  add("query", "Query", "https://bad.example/?key=test");
  add("insecure", "Insecure", "http://remote.example");
  add("bad::id", "Bad ID", url);
  db.exec("INSERT INTO providers VALUES ('broken','Broken','claude','{','{}')");
  const base = { ANTHROPIC_BASE_URL: url, ANTHROPIC_AUTH_TOKEN: "test-key" };
  const catalog = claudeModelRouting("default", base);
  assert.equal(catalog.defaultSource, "OpenDesign");
  assert.equal(catalog.env, base);
  assert.deepEqual(catalog.options.map((o) => o.name).sort(), [
    model + " (OpenDesign)",
    model + " (Other)"
  ]);
  assert.doesNotMatch(
    JSON.stringify(catalog.options),
    /test-key|never-copy|amr-link/
  );
  const selected = claudeModelRouting(route, { ANTHROPIC_API_KEY: "old" });
  assert.equal(selected.env.ANTHROPIC_AUTH_TOKEN, "test-key");
  assert.equal(selected.env.ANTHROPIC_BASE_URL, url);
  assert.equal(selected.env.ANTHROPIC_API_KEY, undefined);
  assert.equal(selected.env.NODE_OPTIONS, undefined);
  assert.equal(selected.model, model);
  add("another", "OpenDesign", url, "different-key");
  const names = claudeModelRouting("default", base);
  assert.equal(new Set(names.options.map((o) => o.name)).size, 3);
  assert.equal(
    names.options.find((o) => o.value === route)?.name,
    model + " (" + names.defaultSource + ")"
  );
  assert.equal(
    claudeModelRouting("default", { ANTHROPIC_BASE_URL: url }).defaultSource,
    undefined
  );
  db.prepare("DELETE FROM providers WHERE id=?").run(id);
  assert.throws(() => claudeModelRouting(route, base), /unavailable/);
});
