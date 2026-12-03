import assert from "node:assert/strict";
import { createServer } from "node:http";
import test from "node:test";
import {
  applyDesktopWindowIntent,
  createAgentWindowIntent,
  createWorkspaceWindowIntent,
  encodeDesktopWindowIntent,
  resolveDesktopWindowIntent
} from "./windowIntent.ts";

test("encodeDesktopWindowIntent includes locale and theme bootstrap parameters", () => {
  const search = encodeDesktopWindowIntent(
    createWorkspaceWindowIntent("workspace-1"),
    {
      dockPlacement: "left",
      locale: "zh-CN",
      reportPredefinePageview: true,
      themeAppearance: "dark",
      themeSource: "dark"
    }
  );

  const params = new URLSearchParams(search);
  assert.equal(params.get("view"), "workspace");
  assert.equal(params.get("workspaceId"), "workspace-1");
  assert.equal(params.get("lang"), "zh-CN");
  assert.equal(params.get("dockPlacement"), "left");
  assert.equal(params.get("reportPredefinePageview"), "1");
  assert.equal(params.get("themeSource"), "dark");
  assert.equal(params.get("theme"), "dark");
});

test("encodeDesktopWindowIntent disables predefine pageview for secondary windows", () => {
  const search = encodeDesktopWindowIntent(
    createAgentWindowIntent({
      provider: "codex",
      workspaceID: "workspace-1"
    }),
    { reportPredefinePageview: false }
  );

  assert.equal(new URLSearchParams(search).get("reportPredefinePageview"), "0");
});

test("encodeDesktopWindowIntent keeps an Agent view separate from the OS preference bootstrap", () => {
  const search = encodeDesktopWindowIntent(
    createAgentWindowIntent({
      provider: "codex",
      workspaceID: "workspace-1"
    }),
    { workspaceUiMode: "os" }
  );

  const params = new URLSearchParams(search);
  assert.equal(params.get("view"), "agent");
  assert.equal(params.get("workspaceUiMode"), "os");
});

test("applyDesktopWindowIntent preserves theme bootstrap parameters in development URLs", () => {
  const url = applyDesktopWindowIntent(
    "http://localhost:5173/",
    createWorkspaceWindowIntent("workspace-1"),
    {
      locale: "en",
      themeAppearance: "light",
      themeSource: "system"
    }
  );

  assert.equal(
    url,
    "http://localhost:5173/?lang=en&themeSource=system&theme=light&view=workspace&workspaceId=workspace-1"
  );
});

test("encodeDesktopWindowIntent includes agent window route parameters", () => {
  const search = encodeDesktopWindowIntent(
    createAgentWindowIntent({
      agentSessionID: " session-1 ",
      agentTargetID: " target-1 ",
      provider: " codex ",
      workspaceID: "workspace-1"
    })
  );

  const params = new URLSearchParams(search);
  assert.equal(params.get("view"), "agent");
  assert.equal(params.get("workspaceId"), "workspace-1");
  assert.equal(params.get("agentSessionId"), "session-1");
  assert.equal(params.get("agentTargetId"), "target-1");
  assert.equal(params.get("provider"), "codex");
  assert.deepEqual(resolveDesktopWindowIntent(search), {
    agentSessionID: "session-1",
    agentTargetID: "target-1",
    kind: "agent",
    provider: "codex",
    workspaceID: "workspace-1"
  });
});

test("opens a standalone Agent draft with a large bootstrap through the renderer HTTP server", async (t) => {
  const server = createServer((_request, response) => response.end("renderer"));
  t.after(() => new Promise<void>((resolve) => server.close(() => resolve())));
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const address = server.address();
  assert.ok(address && typeof address === "object");

  const intent = createAgentWindowIntent({
    agentTargetID: "local:codex",
    agentDirectorySnapshot: createAgentDirectorySnapshot([
      {
        agentTargetId: "local:codex",
        availability: { status: "ready" },
        description: "Provider bootstrap details ".repeat(1_000),
        iconUrl: "tutti-asset://agent/codex.png",
        name: "Codex",
        provider: "codex"
      }
    ]),
    draftPrompt:
      "[Source conversation](mention://agent-session/source?workspaceId=workspace-1)",
    provider: "codex",
    userProjectPath: "C:/Users/test/控制/SMARTLM",
    workspaceID: "workspace-1"
  });
  const url = new URL(
    applyDesktopWindowIntent(`http://127.0.0.1:${address.port}/`, intent)
  );
  const response = await fetch(url);

  assert.equal(response.status, 200);
  assert.equal(await response.text(), "renderer");
  assert.deepEqual(resolveDesktopWindowIntent(url.search, url.hash), intent);
});

test("window location carries an Agent draft into a standalone window", () => {
  const url = new URL(
    applyDesktopWindowIntent(
      "file:///C:/Tutti/index.html",
      createAgentWindowIntent({
        agentTargetID: "target-1",
        autoSubmit: true,
        draftPrompt: " Fix the app ",
        provider: "codex",
        userProjectPath: " /workspace/app ",
        workspaceID: "workspace-1"
      })
    )
  );

  const params = url.searchParams;
  assert.equal(params.has("draftPrompt"), false);
  assert.equal(params.get("autoSubmit"), "1");
  assert.equal(params.get("userProjectPath"), "/workspace/app");
  assert.deepEqual(resolveDesktopWindowIntent(url.search, url.hash), {
    agentSessionID: null,
    agentTargetID: "target-1",
    autoSubmit: true,
    draftPrompt: "Fix the app",
    kind: "agent",
    provider: "codex",
    userProjectPath: "/workspace/app",
    workspaceID: "workspace-1"
  });
});

test("window location carries agent provider target bootstrap", () => {
  const url = new URL(
    applyDesktopWindowIntent(
      "http://localhost:5173/",
      createAgentWindowIntent({
        agentSessionID: "session-1",
        provider: "codex",
        providerStatusSnapshot: {
          capturedAt: "2026-07-07T00:00:00.000Z",
          defaultProvider: "codex",
          error: null,
          isLoading: false,
          pendingActions: [],
          statuses: []
        },
        agentDirectorySnapshot: createAgentDirectorySnapshot([
          {
            agentTargetId: "target-1",
            availability: { status: "ready" },
            iconUrl: "tutti-asset://agent/codex.png",
            maskIconUrl: "tutti-asset://agent/codex-mask.png",
            heroImageUrl: "tutti-asset://agent/codex-hero.jpg",
            name: "Codex",
            provider: "codex"
          }
        ]),
        workspaceID: "workspace-1"
      })
    )
  );

  assert.deepEqual(resolveDesktopWindowIntent(url.search, url.hash), {
    agentSessionID: "session-1",
    agentTargetID: null,
    kind: "agent",
    provider: "codex",
    providerStatusSnapshot: {
      capturedAt: "2026-07-07T00:00:00.000Z",
      defaultProvider: "codex",
      error: null,
      isLoading: false,
      pendingActions: [],
      statuses: []
    },
    agentDirectorySnapshot: createAgentDirectorySnapshot([
      {
        agentTargetId: "target-1",
        availability: { status: "ready" },
        iconUrl: "tutti-asset://agent/codex.png",
        maskIconUrl: "tutti-asset://agent/codex-mask.png",
        heroImageUrl: "tutti-asset://agent/codex-hero.jpg",
        name: "Codex",
        provider: "codex"
      }
    ]),
    workspaceID: "workspace-1"
  });
});

test("window location preserves an explicitly loaded empty agent directory", () => {
  const url = new URL(
    applyDesktopWindowIntent(
      "http://localhost:5173/",
      createAgentWindowIntent({
        agentDirectorySnapshot: createAgentDirectorySnapshot([]),
        provider: "codex",
        workspaceID: "workspace-1"
      })
    )
  );

  assert.deepEqual(resolveDesktopWindowIntent(url.search, url.hash), {
    agentSessionID: null,
    agentTargetID: null,
    agentDirectorySnapshot: createAgentDirectorySnapshot([]),
    kind: "agent",
    provider: "codex",
    workspaceID: "workspace-1"
  });
});

function createAgentDirectorySnapshot(
  agents: readonly import("@tutti-os/agent-gui").AgentGUIAgent[]
) {
  return {
    agents,
    agentTargets: [],
    capturedAtUnixMs: 1780272000000,
    error: null,
    status: "ready" as const
  };
}

test("readInitialDockPlacementFromLocation resolves dock placement from search params", async () => {
  const { readInitialDockPlacementFromLocation } =
    await import("../preferences/index.ts");

  assert.equal(
    readInitialDockPlacementFromLocation("?dockPlacement=left"),
    "left"
  );
  assert.equal(
    readInitialDockPlacementFromLocation("?dockPlacement=invalid"),
    "bottom"
  );
  assert.equal(readInitialDockPlacementFromLocation(""), "bottom");
});
