import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor
} from "@testing-library/react";
import type {
  BotClient,
  BotDefinition,
  BotSaveInput,
  BotTarget
} from "@tutti-os/client-tuttid-ts";
import { Dialog } from "@tutti-os/ui-system";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { applyLocale } from "@renderer/i18n";
import { WorkspaceBotPanel } from "./WorkspaceBotPanel";

const codex: BotTarget = {
  id: "local:codex",
  name: "Codex fixture",
  provider: "codex",
  workspaceWrite: true,
  permissions: ["read-only", "full-access"],
  supportsCachedWebSearch: true,
  importIds: ["codex"]
};
const qoder: BotTarget = {
  id: "workspace-agent:qoder",
  name: "Workspace Qoder fixture",
  provider: "acp:qoder",
  workspaceWrite: false,
  permissions: ["full-access"]
};

type LaunchCatalog = Awaited<ReturnType<BotClient["launchOptions"]>>;

function config(values: string[], defaultValue?: string) {
  return {
    configurable: values.length > 0,
    currentValue: defaultValue,
    defaultValue,
    options: values.map((value) => ({ id: value, value, label: value }))
  };
}

function catalog(
  target: Pick<BotTarget, "provider">,
  model?: string
): LaunchCatalog {
  const codexTarget = target.provider === "codex";
  const effectiveModel = model ?? (codexTarget ? "model-a" : "qoder-model");
  const reasoning = codexTarget
    ? effectiveModel === "model-a"
      ? ["low", "high"]
      : ["low"]
    : ["deep"];
  return {
    provider: target.provider,
    modelConfig: config(
      codexTarget ? ["model-a", "model-b"] : ["qoder-model"],
      effectiveModel
    ),
    permissionConfig: { configurable: false, modes: [] },
    reasoningConfig: config(reasoning, reasoning[0]),
    reasoningOptionsByModel: {},
    speedConfig: config(
      codexTarget && effectiveModel === "model-a" ? ["standard", "fast"] : []
    ),
    effectiveSettings: { model: effectiveModel },
    runtimeContext: {
      modelConfiguration: {
        source: codexTarget ? "provider-native" : "model-plan"
      }
    },
    commands: [],
    skills: [],
    capabilityCatalog: [],
    behavior: {
      modelOptionsAuthoritative: false,
      collapseModelOptionsToLatest: false,
      refreshModelOptionsAfterSettings: false,
      prewarmDraftSession: false,
      planModeExclusiveWithPermissionMode: false
    }
  };
}

function fixture() {
  const launchOptions = vi.fn<BotClient["launchOptions"]>(
    async (_ws, target, model) => catalog(target, model)
  );
  const save = vi.fn<BotClient["save"]>(async (body: BotSaveInput) => ({
    ...body,
    id: "saved-bot",
    revision: (body.expectedRevision ?? 0) + 1,
    name: body.name || "Imported fixture",
    agentTargetId: body.agentTargetId ?? codex.id,
    permission: body.permission ?? "read-only",
    allowReferences: body.allowReferences ?? false,
    importedSkills: Object.entries(body.skillFiles ?? {}).map(([id, text]) => ({
      id,
      title: id,
      text
    }))
  }));
  const client = {
    targets: async () => [codex, qoder],
    launchOptions,
    save,
    calls: async () => ({ items: [] }),
    experience: async () => ({ items: [] }),
    triggers: async () => ({ items: [] })
  } as unknown as BotClient;
  return { client, save, launchOptions };
}

function panel(client: BotClient, initialBot?: BotDefinition) {
  return render(
    <Dialog open>
      <WorkspaceBotPanel
        client={client}
        workspaceId="workspace-fixture"
        catalog={[]}
        initialBot={initialBot}
        onCatalogChanged={() => undefined}
        onCloseAutoFocus={() => undefined}
        onConfigureRuntime={() => undefined}
      />
    </Dialog>
  );
}

function asMarkdown(name: string, contents: string, relativePath?: string) {
  const file = new File([contents], name);
  return Object.assign(file, {
    text: async () => contents,
    ...(relativePath ? { webkitRelativePath: relativePath } : {})
  });
}

const field = (label: string) => screen.getByRole("combobox", { name: label });

async function choose(label: string, option: string) {
  const select = field(label);
  await waitFor(() =>
    expect((select as HTMLButtonElement).disabled).toBe(false)
  );
  fireEvent.keyDown(select, { key: "ArrowDown" });
  fireEvent.click(await screen.findByRole("option", { name: option }));
}

beforeEach(() => {
  applyLocale("en");
  Element.prototype.scrollIntoView ??= () => undefined;
});

afterEach(cleanup);

test("creates and reopens a Bot with explicit launch choices, independent discussion tools and colliding Skill names", async () => {
  const { client, save } = fixture();
  const view = panel(client);
  fireEvent.change(screen.getByRole("textbox", { name: "Name" }), {
    target: { value: "Review fixture" }
  });
  await screen.findByRole("option", { name: codex.name });
  fireEvent.change(field("Agent runtime"), { target: { value: codex.id } });
  await choose("Model override", "model-a");
  await choose("Reasoning effort", "high");
  await choose("Speed", "fast");
  fireEvent.change(field("Permission ceiling"), {
    target: { value: "full-access" }
  });
  fireEvent.click(screen.getByRole("checkbox", { name: /Cached web search/ }));
  fireEvent.click(
    screen.getByRole("checkbox", { name: "Allow selected message references" })
  );
  fireEvent.change(screen.getByLabelText("Attach a Markdown Skill"), {
    target: {
      files: [
        asMarkdown("SKILL.md", "first text"),
        asMarkdown("SKILL.md", "second text")
      ]
    }
  });
  const first = await screen.findByRole("checkbox", { name: "SKILL" });
  const second = screen.getByRole<HTMLInputElement>("checkbox", {
    name: "SKILL (2)"
  });
  expect(second.checked).toBe(false);
  fireEvent.click(first);
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  expect(save.mock.calls[0]?.[0]).toMatchObject({
    model: "model-a",
    reasoningEffort: "high",
    speed: "fast",
    confirmFullAccess: true,
    webSearch: true,
    allowReferences: false,
    allowSharedMaterials: true,
    approvedSkills: ["local-skills/SKILL.md"],
    skillFiles: {
      "local-skills/SKILL.md": "first text",
      "local-skills/SKILL (2).md": "second text"
    }
  });
  const saved = await save.mock.results[0]?.value;
  expect(saved).toBeDefined();
  view.unmount();
  panel(client, saved);
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  await waitFor(() =>
    expect(field("Reasoning effort").textContent).toBe("high")
  );
  expect(
    screen.getByRole<HTMLInputElement>("checkbox", { name: "SKILL" }).checked
  ).toBe(true);
  fireEvent.click(screen.getByRole("checkbox", { name: "SKILL" }));
  await choose("Model override", "model-b");
  await waitFor(() =>
    expect(field("Reasoning effort").textContent).toContain("Agent default")
  );
  expect(screen.queryByRole("combobox", { name: "Speed" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
  expect(save.mock.calls[1]?.[0]).toMatchObject({
    expectedRevision: 1,
    model: "model-b",
    reasoningEffort: undefined,
    speed: undefined,
    approvedSkills: []
  });
});

test("modern Orca import keeps only portable choices and switching Agents discards stale catalog results", async () => {
  const { client, save, launchOptions } = fixture();
  let completeCodex: (options: LaunchCatalog) => void = () => undefined;
  launchOptions.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        completeCodex = resolve;
      })
  );
  panel(client);
  await screen.findByRole("option", { name: codex.name });
  fireEvent.change(screen.getByLabelText("Import Orca Bot folder"), {
    target: {
      files: [
        asMarkdown(
          "bot.json",
          JSON.stringify({
            name: "Orca fixture",
            agent: "codex",
            model: "legacy-model",
            launch: {
              model: "model-a",
              options: { effort: "high", fastMode: "true" }
            },
            permissionMode: "full-access"
          }),
          "fixture/bot.json"
        )
      ]
    }
  });
  await waitFor(() =>
    expect(launchOptions).toHaveBeenCalledWith(
      "workspace-fixture",
      expect.objectContaining({ id: codex.id }),
      "model-a",
      expect.any(AbortSignal)
    )
  );
  expect((field("Permission ceiling") as HTMLSelectElement).value).toBe(
    "read-only"
  );
  fireEvent.change(field("Agent runtime"), { target: { value: qoder.id } });
  await act(async () => completeCodex(catalog(codex, "model-a")));
  await choose("Reasoning effort", "deep");
  expect((field("Permission ceiling") as HTMLSelectElement).value).toBe("");
  fireEvent.change(field("Permission ceiling"), {
    target: { value: "full-access" }
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  expect(save.mock.calls[0]?.[0]).toMatchObject({
    agentTargetId: qoder.id,
    permission: "full-access",
    model: undefined,
    reasoningEffort: "deep",
    speed: undefined,
    webSearch: false
  });
});

test("preserves saved launch values after a load failure and clears unverified choices after an explicit model change", async () => {
  const { client, save, launchOptions } = fixture();
  const existing: BotDefinition = {
    id: "existing",
    revision: 1,
    name: "Existing fixture",
    agentTargetId: codex.id,
    permission: "read-only",
    allowReferences: false,
    model: "model-a",
    reasoningEffort: "high",
    speed: "fast"
  };
  launchOptions.mockRejectedValueOnce(new Error("catalog unavailable"));
  panel(client, existing);
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  await screen.findByRole("button", { name: "Refresh options" });
  expect(field("Reasoning effort").textContent).toContain("high");
  expect(field("Speed").textContent).toContain("fast");
  fireEvent.click(screen.getByRole("button", { name: "Refresh options" }));
  await waitFor(() =>
    expect(field("Reasoning effort").textContent).toBe("high")
  );
  launchOptions.mockRejectedValueOnce(
    new Error("new model could not be verified")
  );
  await choose("Model override", "model-b");
  await screen.findByText(/Changing the model reset dependent choices/);
  await screen.findByRole("button", { name: "Refresh options" });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  expect(save.mock.calls[0]?.[0]).toMatchObject({
    model: "model-b",
    reasoningEffort: undefined,
    speed: undefined
  });
});
