import "@testing-library/jest-dom/vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import {
  OrchestratorContext,
  useSessionOrchestrator
} from "./composer/useSessionOrchestrator";
import type { AgentGUIRuntime } from "../../agentActivityRuntime";
import { useState } from "react";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@tutti-os/ui-system";
import {
  AgentModelReasoningDropdown,
  AgentPermissionModeDropdown
} from "./AgentComposerSettingsMenus";
import type { AgentGUIComposerSettingsVM } from "./model/agentGuiNodeTypes";
import type { AgentComposerSettingsMenuLabels } from "./model/composerSettingsMenuModel";
import {
  CODEX_FULL_ACCESS_WARNING_ACKNOWLEDGEMENT_STORAGE_KEY,
  isCodexFullAccessWarningAcknowledged
} from "./view/agentFullAccessWarningPreference";

beforeAll(() => {
  Object.defineProperties(HTMLElement.prototype, {
    hasPointerCapture: { configurable: true, value: () => false },
    releasePointerCapture: { configurable: true, value: () => undefined },
    setPointerCapture: { configurable: true, value: () => undefined }
  });
});

beforeEach(() => {
  globalThis.localStorage.clear();
});

function renderOrchestratorPicker() {
  let secondLabel = "Catalog Sol";
  const catalog = vi.fn(
    async ({
      agentTargetId,
      settings
    }: {
      agentTargetId: string;
      settings: { model?: string };
    }) => {
      const foreign = agentTargetId === "extension:b";
      const high = settings.model === "second";
      return {
        models: foreign
          ? [
              { value: "first", label: "First" },
              ...(secondLabel ? [{ value: "second", label: secondLabel }] : [])
            ]
          : composerModelSettings().availableModels,
        effectiveSettings: {
          model: settings.model || (foreign ? "first" : "gpt-5.5"),
          reasoningEffort: "low"
        },
        reasoningEfforts: high
          ? [
              { value: "low", label: "Low" },
              { value: "high", label: "Actual high" }
            ]
          : [{ value: "low", label: "Low" }]
      };
    }
  );
  const target = {
    targetId: "item",
    agentTargetId: "local:a",
    label: "Agent A",
    provider: "a",
    ref: { kind: "local", provider: "a" }
  };
  const settings = composerModelSettings();
  const onSettingsChange = vi.fn();
  function Picker({ session }: { session: string }) {
    const controller = useSessionOrchestrator(
      {
        workspaceId: "ws",
        agentSessionId: session,
        sessionOrchestratorEnabled: true,
        selectedAgentTarget: target,
        composerSettings: settings,
        agentTargets: [
          target,
          {
            ...target,
            agentTargetId: "extension:b",
            label: "Agent B",
            provider: "b"
          }
        ]
      },
      { getComposerOptions: catalog } as unknown as AgentGUIRuntime
    );
    return (
      <OrchestratorContext.Provider value={controller}>
        <AgentModelReasoningDropdown
          composerSettings={settings}
          labels={modelSettingsLabels}
          onSettingsChange={onSettingsChange}
        />
      </OrchestratorContext.Provider>
    );
  }
  const { rerender } = render(<Picker session="s1" />);
  const open = () =>
    fireEvent.keyDown(screen.getByRole("button", { name: "Model" }), {
      key: "Enter"
    });
  return {
    open,
    Picker,
    rerender,
    catalog,
    onSettingsChange,
    rename: (label: string) => {
      secondLabel = label;
    }
  };
}

describe("AgentModelReasoningDropdown", () => {
  it("toggles Orchestrator once when the full click lands during the menu exit animation", async () => {
    const { open } = renderOrchestratorPicker();
    const computedStyle = window.getComputedStyle;
    // jsdom does not update a previously read CSSStyleDeclaration like Chromium.
    const style = vi
      .spyOn(window, "getComputedStyle")
      .mockImplementation((node) => {
        const result = computedStyle(node);
        if (node.getAttribute("role") === "menu") {
          Object.defineProperty(result, "animationName", {
            get: () =>
              node.getAttribute("data-state") === "closed" ? "exit" : "enter"
          });
        }
        return result;
      });
    try {
      open();
      const item = await screen.findByRole("menuitem", {
        name: "Orchestrator"
      });
      const pointer = { button: 0, pointerType: "mouse" };
      fireEvent.pointerDown(item, pointer);
      expect(item).toBeInTheDocument();
      fireEvent.pointerUp(item, pointer);
      fireEvent.click(item, { detail: 1 });
      expect(
        screen.getByRole("button", { name: "Model", hidden: true })
      ).toHaveTextContent("Orchestrator");
    } finally {
      style.mockRestore();
    }
  });
  it.each(["Orchestrator", "Configure Orchestrator"])(
    "activates %s on primary pointer down even when the embedded menu receives no click",
    async (name) => {
      const { onSettingsChange, catalog } = renderOrchestratorPicker();
      const trigger = screen.getByRole("button", { name: "Model" });
      const pointer = { button: 0, pointerType: "mouse", ctrlKey: false };
      fireEvent.pointerDown(trigger, pointer);
      const item = await screen.findByRole("menuitem", { name });
      fireEvent.pointerDown(item, { ...pointer, button: 2 });
      expect(screen.getByRole("menu")).toBeInTheDocument();
      fireEvent.pointerDown(item, pointer);
      if (name === "Orchestrator") {
        expect(trigger).toHaveTextContent("Orchestrator");
        expect(catalog).not.toHaveBeenCalled();
      } else {
        expect(
          await screen.findByRole("dialog", { name: "Orchestrator" })
        ).toBeVisible();
        expect(trigger).not.toHaveTextContent("Orchestrator");
        expect(catalog).toHaveBeenCalledTimes(1);
      }
      expect(screen.queryByRole("menu")).not.toBeInTheDocument();
      expect(onSettingsChange).not.toHaveBeenCalled();
    }
  );
  it("configures independent agent/model/effort values from the live catalog, persists them per session and exits on an ordinary model pick", async () => {
    const { open, Picker, rerender, catalog, onSettingsChange, rename } =
      renderOrchestratorPicker();
    async function configure() {
      open();
      fireEvent.click(
        await screen.findByRole("menuitem", { name: /Configure Orchestrator/i })
      );
      await waitFor(() =>
        expect(
          screen.getByRole("button", { name: /Save combination/i })
        ).toBeEnabled()
      );
    }
    async function choose(name: RegExp, option: string) {
      const control = await screen.findByRole("combobox", { name });
      await waitFor(() => expect(control).toBeEnabled());
      fireEvent.keyDown(control, { key: "Enter" });
      expect(await screen.findByRole("listbox")).toHaveStyle({
        zIndex: "var(--z-dialog-popover)"
      });
      fireEvent.click(await screen.findByRole("option", { name: option }));
    }
    await configure();
    expect(screen.getAllByText("Agent A")).toHaveLength(3);
    await choose(/Execute Agent/i, "Agent B");
    await choose(/Execute Model/i, "Catalog Sol");
    await choose(/Execute Reasoning/i, "Actual high");
    expect(catalog).toHaveBeenCalledWith(
      expect.objectContaining({
        previewOnly: true,
        agentTargetId: "extension:b",
        settings: { model: "second" }
      })
    );
    // Refresh the unsaved combination, not the stored preset. Plan and review
    // share one request, while the execution model uses its own effort list.
    const refresh = () =>
      fireEvent.click(screen.getByRole("button", { name: /Refresh models/i }));
    rename("Catalog Sol renamed");
    catalog.mockClear();
    refresh();
    expect(
      screen.getByRole("button", { name: /Save combination/i })
    ).toBeDisabled();
    await screen.findByText("Catalog Sol renamed");
    expect(catalog).toHaveBeenCalledTimes(2);
    expect(catalog).toHaveBeenCalledWith(
      expect.objectContaining({
        agentTargetId: "extension:b",
        settings: { model: "second" },
        waitForFreshModelCatalog: true
      })
    );
    expect(
      screen.getByRole("combobox", { name: /Execute Reasoning/i })
    ).toHaveTextContent("Actual high");
    rename("");
    refresh();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      /Unavailable model/i
    );
    expect(
      screen.getByRole("button", { name: /Save combination/i })
    ).toBeDisabled();
    catalog.mockRejectedValueOnce(new Error("catalog unavailable"));
    refresh();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      /Could not load models/i
    );
    expect(
      screen.getByRole("button", { name: /Save combination/i })
    ).toBeDisabled();
    rename("Catalog Sol restored");
    refresh();
    await screen.findByText("Catalog Sol restored");
    rename("Latest Sol");
    await choose(/Execute Model/i, "First");
    await choose(/Execute Model/i, "Latest Sol");
    await choose(/Execute Reasoning/i, "Actual high");
    expect(
      screen.getByRole("combobox", { name: /Execute Model/i })
    ).toHaveTextContent("Latest Sol");
    fireEvent.click(screen.getByRole("button", { name: /Save combination/i }));
    expect(screen.getByRole("button", { name: "Model" })).toHaveTextContent(
      "Orchestrator"
    );
    rerender(<Picker session="s2" />);
    expect(screen.getByRole("button", { name: "Model" })).not.toHaveTextContent(
      "Orchestrator"
    );
    rerender(<Picker session="s1" />);
    await configure();
    expect(
      screen.getByRole("combobox", { name: /Execute Reasoning/i })
    ).toHaveTextContent("Actual high");
    expect(
      screen.getByRole("combobox", { name: /Review Agent/i })
    ).toHaveTextContent("Agent A");
    fireEvent.click(screen.getByRole("button", { name: /Cancel/i }));
    open();
    fireEvent.click(await screen.findByText("GPT-5.4"), { detail: 0 });
    expect(onSettingsChange).toHaveBeenCalledWith({ model: "gpt-5.4" });
    expect(screen.getByRole("button", { name: "Model" })).not.toHaveTextContent(
      "Orchestrator"
    );
  });
  it.each(["pointer", "keyboard"])(
    "changes only reasoning from its own menu via %s",
    async (activation) => {
      const onSettingsChange = vi.fn();
      const onRetryComposerOptions = vi.fn();
      const settings: AgentGUIComposerSettingsVM = {
        ...composerModelSettings(),
        supportsReasoningEffort: true,
        reasoningUnavailable: false,
        selectedReasoningEffortValue: "low",
        availableReasoningEfforts: [
          { value: "low", label: "Low" },
          { value: "high", label: "High" }
        ]
      };
      render(
        <AgentModelReasoningDropdown
          composerSettings={settings}
          labels={modelSettingsLabels}
          onRetryComposerOptions={onRetryComposerOptions}
          onSettingsChange={onSettingsChange}
        />
      );

      fireEvent.keyDown(screen.getByRole("button", { name: "Reasoning" }), {
        key: "Enter"
      });

      expect(
        await screen.findByRole("menuitemradio", { name: "Low" })
      ).toHaveAttribute("aria-checked", "true");
      expect(screen.queryByText("Model selection")).not.toBeInTheDocument();
      const option = screen.getByRole("menuitemradio", { name: "High" });
      if (activation === "pointer") {
        fireEvent.pointerDown(option, { button: 0, pointerType: "mouse" });
      } else {
        fireEvent.click(option, { detail: 0 });
      }

      expect(onSettingsChange).toHaveBeenCalledExactlyOnceWith({
        reasoningEffort: "high"
      });
      expect(onRetryComposerOptions).not.toHaveBeenCalled();
    }
  );

  it("favorites a model without selecting the parent menu item", async () => {
    const onSettingsChange = vi.fn();
    render(
      <AgentModelReasoningDropdown
        composerSettings={{
          ...composerModelSettings(),
          modelChoiceHistory: { targetId: "target-1", catalog: null }
        }}
        labels={modelSettingsLabels}
        onSettingsChange={onSettingsChange}
      />
    );

    fireEvent.pointerDown(screen.getByRole("button", { name: "Model" }), {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });
    const favoriteToggle = (
      await screen.findAllByRole("button", { name: "Add to favorites" })
    )[1]!;

    fireEvent.pointerDown(favoriteToggle, {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });
    fireEvent.pointerUp(favoriteToggle, {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });

    expect(onSettingsChange).not.toHaveBeenCalled();
    expect(
      screen.getByRole("button", { name: "Remove from favorites" })
    ).toHaveAttribute("data-favorited", "true");
    expect(
      globalThis.localStorage.getItem(
        "agent-gui:composer-model-favorites:target-1"
      )
    ).toBe('["gpt-5.4"]');
    expect(
      globalThis.localStorage.getItem(
        "agent-gui:composer-model-favorites:default"
      )
    ).toBeNull();
    expect(screen.getByText("Model selection")).toBeInTheDocument();
  });

  it("favorites a model through keyboard click activation", async () => {
    const onSettingsChange = vi.fn();
    render(
      <AgentModelReasoningDropdown
        composerSettings={composerModelSettings()}
        labels={modelSettingsLabels}
        modelHistoryTargetId="target-1"
        onSettingsChange={onSettingsChange}
      />
    );

    fireEvent.pointerDown(screen.getByRole("button", { name: "Model" }), {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });
    const favoriteToggle = (
      await screen.findAllByRole("button", { name: "Add to favorites" })
    )[1]!;

    fireEvent.click(favoriteToggle, { detail: 0 });

    expect(onSettingsChange).not.toHaveBeenCalled();
    expect(
      screen.getByRole("button", { name: "Remove from favorites" })
    ).toHaveAttribute("data-favorited", "true");
    expect(
      globalThis.localStorage.getItem(
        "agent-gui:composer-model-favorites:target-1"
      )
    ).toBe('["gpt-5.4"]');
    expect(screen.getByText("Model selection")).toBeInTheDocument();
  });

  it("hides favorite controls when model history has no exact target", async () => {
    render(
      <AgentModelReasoningDropdown
        composerSettings={{
          ...composerModelSettings(),
          modelChoiceHistory: { targetId: null, catalog: null }
        }}
        labels={modelSettingsLabels}
        onSettingsChange={vi.fn()}
      />
    );

    fireEvent.pointerDown(screen.getByRole("button", { name: "Model" }), {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });

    expect(await screen.findByText("Model selection")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Add to favorites" })
    ).not.toBeInTheDocument();
  });

  it("asks before sending history to another model supplier and supports cancel", async () => {
    const onSettingsChange = vi.fn();
    const deep = "cc-switch/deepseek::flash";
    const cloud = "cc-switch/ollama::flash";
    const settings = {
      ...composerModelSettings(),
      modelSwitchSessionId: "existing",
      selectedModelValue: deep,
      availableModels: [
        { label: "flash (DeepSeek)", value: deep },
        { label: "flash (Ollama Cloud)", value: cloud }
      ]
    };
    render(
      <AgentModelReasoningDropdown
        composerSettings={settings}
        labels={modelSettingsLabels}
        onSettingsChange={onSettingsChange}
      />
    );
    async function chooseCloud() {
      const trigger = screen.getByRole("button", { name: "Model" });
      expect(trigger).toHaveTextContent("DeepSeek");
      fireEvent.keyDown(trigger, { key: "Enter" });
      const rows = await screen.findAllByTestId("agent-gui-model-option");
      const row = rows.find((item) =>
        item.textContent?.includes("Ollama Cloud")
      );
      expect(row).toBeDefined();
      fireEvent.click(row!, { detail: 0 });
      expect(await screen.findByRole("dialog")).toHaveTextContent(
        "Ollama Cloud"
      );
      expect(onSettingsChange).not.toHaveBeenCalled();
    }
    await chooseCloud();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await chooseCloud();
    fireEvent.click(screen.getByRole("button", { name: "Switch provider" }));
    expect(onSettingsChange).toHaveBeenCalledExactlyOnceWith({ model: cloud });
  });

  it.each([
    { session: "existing", current: "cc-switch/deepseek::flash" },
    { session: "existing", current: "default" },
    { session: null, current: "cc-switch/ollama::flash" }
  ])(
    "selects without a dialog for a draft or the same supplier ($session, $current)",
    async ({ session, current }) => {
      const onSettingsChange = vi.fn();
      const pro = "cc-switch/deepseek::pro";
      render(
        <AgentModelReasoningDropdown
          composerSettings={{
            ...composerModelSettings(),
            modelSwitchSessionId: session,
            selectedModelValue: current,
            availableModels: [
              { value: "default", label: "Default (DeepSeek)" },
              { value: "cc-switch/deepseek::flash", label: "flash (DeepSeek)" },
              {
                value: "cc-switch/ollama::flash",
                label: "flash (Ollama Cloud)"
              },
              { value: pro, label: "pro (DeepSeek)" }
            ]
          }}
          labels={modelSettingsLabels}
          onSettingsChange={onSettingsChange}
        />
      );
      fireEvent.keyDown(screen.getByRole("button", { name: "Model" }), {
        key: "Enter"
      });
      const rows = await screen.findAllByTestId("agent-gui-model-option");
      fireEvent.click(
        rows.find((item) => item.textContent?.includes("Pro (DeepSeek)"))!,
        { detail: 0 }
      );
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(onSettingsChange).toHaveBeenCalledExactlyOnceWith({ model: pro });
    }
  );

  it("shows the typed model consumption multiplier", async () => {
    render(
      <TooltipProvider delayDuration={0}>
        <AgentModelReasoningDropdown
          composerSettings={{
            ...composerModelSettings(),
            availableModels: [
              {
                label: "Hy3",
                value: "hy3",
                consumptionMultiplier: "0.71"
              }
            ],
            draftSettings: {
              ...composerModelSettings().draftSettings,
              model: "hy3"
            },
            selectedModelValue: "hy3"
          }}
          labels={modelSettingsLabels}
          onSettingsChange={vi.fn()}
        />
      </TooltipProvider>
    );

    fireEvent.pointerDown(screen.getByRole("button", { name: "Model" }), {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });
    fireEvent.pointerMove(await screen.findByTestId("agent-gui-model-option"), {
      pointerType: "mouse"
    });

    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip).toHaveTextContent("Hy3");
    expect(tooltip).toHaveTextContent("Consumption rate");
    expect(tooltip).toHaveTextContent("0.71x multiplier");
  });

  it("retries composer options from the compact error state", async () => {
    const onRetryComposerOptions = vi.fn();
    render(
      <AgentModelReasoningDropdown
        composerSettings={{
          ...composerSettings(),
          composerOptionsError: true
        }}
        labels={{ ...modelSettingsLabels, retry: "Try again" }}
        onRetryComposerOptions={onRetryComposerOptions}
        onSettingsChange={vi.fn()}
      />
    );

    const retryButton = screen.getByRole("button", { name: "Try again" });
    expect(retryButton).toHaveAttribute(
      "data-agent-composer-options-state",
      "error"
    );
    expect(
      retryButton.querySelector(
        '[data-agent-composer-options-retry-icon="true"]'
      )
    ).not.toBeNull();
    expect(
      screen.getByText("Configuration failed to load")
    ).toBeInTheDocument();
    expect(screen.queryByText("Default model")).not.toBeInTheDocument();
    fireEvent.focus(retryButton);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Shared Agent information failed to load. Click to retry"
    );
    fireEvent.click(retryButton);

    expect(onRetryComposerOptions).toHaveBeenCalledTimes(1);
    expect(screen.queryByText("Model selection")).not.toBeInTheDocument();
  });

  it("requests a fresh model catalog when the model picker opens", async () => {
    const onRetryComposerOptions = vi.fn();
    render(
      <AgentModelReasoningDropdown
        composerSettings={composerModelSettings()}
        labels={modelSettingsLabels}
        onRetryComposerOptions={onRetryComposerOptions}
        onSettingsChange={vi.fn()}
      />
    );

    fireEvent.pointerDown(screen.getByRole("button", { name: "Model" }), {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });

    expect(await screen.findByText("Model selection")).toBeInTheDocument();
    expect(onRetryComposerOptions).toHaveBeenCalledWith({
      waitForFreshModelCatalog: true
    });
  });

  it("disables the compact retry while composer options are loading", () => {
    const onRetryComposerOptions = vi.fn();
    render(
      <AgentModelReasoningDropdown
        composerSettings={{
          ...composerSettings(),
          composerOptionsError: true,
          composerOptionsLoadStatus: "loading"
        }}
        labels={{ ...modelSettingsLabels, retry: "Try again" }}
        onRetryComposerOptions={onRetryComposerOptions}
        onSettingsChange={vi.fn()}
      />
    );

    const retryButton = screen.getByRole("button", { name: "Try again" });
    expect(retryButton).toBeDisabled();
    fireEvent.click(retryButton);

    expect(onRetryComposerOptions).not.toHaveBeenCalled();
  });
});

describe("AgentPermissionModeDropdown", () => {
  it("dispatches one settings change for one permission selection", async () => {
    const onSettingsChange = vi.fn();
    render(
      <AgentPermissionModeDropdown
        composerSettings={composerSettings()}
        provider="claude-code"
        labels={{
          loadingOptions: "Loading permission modes",
          permissionLabel: "Permission mode"
        }}
        onSettingsChange={onSettingsChange}
      />
    );

    fireEvent.pointerDown(
      screen.getByRole("combobox", { name: "Permission mode" }),
      { button: 0, ctrlKey: false, pointerType: "mouse" }
    );
    const option = await screen.findByRole("option", { name: "Accept edits" });
    fireEvent.pointerDown(option, { button: 0, ctrlKey: false });
    fireEvent.click(option);

    expect(onSettingsChange).toHaveBeenCalledTimes(1);
    expect(onSettingsChange).toHaveBeenCalledWith({
      permissionModeId: "acceptEdits",
      planMode: false
    });
  });

  it("requires confirmation before enabling Codex full access", async () => {
    const onLinkAction = vi.fn();
    const onSettingsChange = vi.fn();
    render(
      <AgentPermissionModeDropdown
        composerSettings={composerSettingsWithFullAccess()}
        onLinkAction={onLinkAction}
        provider="codex"
        labels={{
          loadingOptions: "Loading permission modes",
          permissionLabel: "Permission mode"
        }}
        onSettingsChange={onSettingsChange}
      />
    );

    await selectPermissionOption("Full access");

    expect(onSettingsChange).not.toHaveBeenCalled();
    expect(
      screen.getByRole("dialog", { name: "Enable full access?" })
    ).toBeInTheDocument();

    const learnMoreLink = screen.getByRole("link", { name: "Learn more" });
    expect(learnMoreLink).toHaveClass("text-primary");
    fireEvent.click(learnMoreLink);
    expect(onLinkAction).toHaveBeenCalledWith({
      source: "agent-full-access-warning",
      type: "open-url",
      url: "https://deploymentsafety.openai.com/gpt-5-6"
    });
    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: "Enable full access?" })
      ).not.toBeInTheDocument();
    });
    expect(onSettingsChange).not.toHaveBeenCalled();

    await selectPermissionOption("Full access");
    fireEvent.click(screen.getByRole("button", { name: "Enable full access" }));

    expect(onSettingsChange).toHaveBeenCalledTimes(1);
    expect(onSettingsChange).toHaveBeenCalledWith({
      permissionModeId: "full-access",
      planMode: false
    });
    expect(isCodexFullAccessWarningAcknowledged()).toBe(true);
    expect(
      globalThis.localStorage.getItem(
        CODEX_FULL_ACCESS_WARNING_ACKNOWLEDGEMENT_STORAGE_KEY
      )
    ).toBe("1");
  });

  it("keeps full access selected after confirmation", async () => {
    function Harness() {
      const [permissionModeId, setPermissionModeId] = useState("read-only");
      const settings = composerSettingsWithFullAccess();
      settings.draftSettings.permissionModeId = permissionModeId;
      settings.selectedPermissionModeValue = permissionModeId;
      return (
        <AgentPermissionModeDropdown
          composerSettings={settings}
          provider="codex"
          labels={{
            loadingOptions: "Loading permission modes",
            permissionLabel: "Permission mode"
          }}
          onSettingsChange={(patch) => {
            if (patch.permissionModeId) {
              setPermissionModeId(patch.permissionModeId);
            }
          }}
        />
      );
    }

    render(<Harness />);
    await selectPermissionOption("Full access");
    fireEvent.click(screen.getByRole("button", { name: "Enable full access" }));

    expect(
      screen.getByRole("combobox", {
        hidden: true,
        name: "Permission mode"
      })
    ).toHaveTextContent("Full access");
  });

  it("keeps the current Codex mode when full access is canceled", async () => {
    const onSettingsChange = vi.fn();
    render(
      <AgentPermissionModeDropdown
        composerSettings={composerSettingsWithFullAccess()}
        provider="codex"
        labels={{
          loadingOptions: "Loading permission modes",
          permissionLabel: "Permission mode"
        }}
        onSettingsChange={onSettingsChange}
      />
    );

    await selectPermissionOption("Full access");
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    expect(onSettingsChange).not.toHaveBeenCalled();
  });

  it("does not gate another provider's full-access mode", async () => {
    const onSettingsChange = vi.fn();
    render(
      <AgentPermissionModeDropdown
        composerSettings={composerSettingsWithFullAccess()}
        provider="opencode"
        labels={{
          loadingOptions: "Loading permission modes",
          permissionLabel: "Permission mode"
        }}
        onSettingsChange={onSettingsChange}
      />
    );

    await selectPermissionOption("Full access");

    expect(onSettingsChange).toHaveBeenCalledTimes(1);
    expect(
      screen.queryByRole("dialog", { name: "Enable full access?" })
    ).not.toBeInTheDocument();
  });

  it("explains why permission changes are disabled during a running turn", async () => {
    const onSettingsChange = vi.fn();
    render(
      <AgentPermissionModeDropdown
        composerSettings={composerSettings()}
        disabled
        disabledTooltip="Permissions cannot change during a running turn"
        provider="codex"
        labels={{
          loadingOptions: "Loading permission modes",
          permissionLabel: "Permission mode"
        }}
        onSettingsChange={onSettingsChange}
      />
    );

    const trigger = screen.getByRole("combobox", {
      name: "Permission mode"
    });
    expect(trigger).toBeDisabled();

    const tooltipTarget = trigger.parentElement;
    expect(tooltipTarget).not.toBeNull();
    fireEvent.pointerMove(tooltipTarget as HTMLElement, {
      pointerType: "mouse"
    });

    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Permissions cannot change during a running turn"
    );
    expect(onSettingsChange).not.toHaveBeenCalled();
  });
});

async function selectPermissionOption(optionName: string): Promise<void> {
  fireEvent.pointerDown(
    screen.getByRole("combobox", { name: "Permission mode" }),
    { button: 0, ctrlKey: false, pointerType: "mouse" }
  );
  const option = await screen.findByRole("option", { name: optionName });
  fireEvent.pointerDown(option, { button: 0, ctrlKey: false });
  fireEvent.click(option);
}

function composerSettingsWithFullAccess(): AgentGUIComposerSettingsVM {
  return {
    ...composerSettings(),
    availablePermissionModes: [
      { label: "Ask for approval", value: "read-only" },
      { label: "Full access", value: "full-access" }
    ],
    draftSettings: {
      ...composerSettings().draftSettings,
      permissionModeId: "read-only"
    },
    selectedPermissionModeValue: "read-only"
  };
}

function composerSettings(): AgentGUIComposerSettingsVM {
  return {
    availableModels: [],
    availablePermissionModes: [
      { label: "Default", value: "default" },
      { label: "Accept edits", value: "acceptEdits" }
    ],
    availableReasoningEfforts: [],
    availableSpeeds: [],
    draftSettings: {
      browserUse: true,
      computerUse: true,
      model: null,
      permissionModeId: "default",
      planMode: false,
      reasoningEffort: null,
      speed: null
    },
    isSettingsLoading: false,
    modelUnavailable: true,
    permissionModeUnavailable: false,
    planExclusiveWithPermissionMode: true,
    reasoningUnavailable: true,
    selectedPermissionModeValue: "default",
    sessionSettings: null,
    speedUnavailable: true,
    supportsModel: false,
    supportsPermissionMode: true,
    supportsPlanMode: true,
    supportsReasoningEffort: false,
    supportsSpeed: false
  };
}

function composerModelSettings(): AgentGUIComposerSettingsVM {
  return {
    ...composerSettings(),
    availableModels: [
      { label: "GPT-5.5", value: "gpt-5.5" },
      { label: "GPT-5.4", value: "gpt-5.4" }
    ],
    draftSettings: {
      ...composerSettings().draftSettings,
      model: "gpt-5.5"
    },
    modelUnavailable: false,
    selectedModelValue: "gpt-5.5",
    supportsModel: true
  };
}

const modelSettingsLabels: AgentComposerSettingsMenuLabels = {
  modelLabel: "Model",
  modelSelectionLabel: "Model selection",
  modelContextWindowSuffix: "context window",
  modelTooltipVersionLabel: "Version",
  defaultModel: "Default model",
  loadingOptions: "Loading…",
  optionsLoadFailed: "Configuration failed to load",
  retry: "Try again",
  retryTooltip: "Shared Agent information failed to load. Click to retry",
  inheritedUnavailable: "Unavailable",
  reasoningLabel: "Reasoning",
  reasoningDegreeLabel: "Reasoning degree",
  reasoningOptionDefault: "Default",
  reasoningOptionMinimal: "Minimal",
  reasoningOptionLow: "Low",
  reasoningOptionMedium: "Medium",
  reasoningOptionHigh: "High",
  reasoningOptionXHigh: "X-High",
  reasoningOptionMax: "Max",
  reasoningOptionUltra: "Ultra",
  speedLabel: "Speed",
  speedSelectionLabel: "Speed",
  speedOptionStandard: "Standard",
  speedOptionStandardDescription: "Standard speed",
  speedOptionFast: "Fast",
  speedOptionFastDescription: "Fast speed",
  permissionLabel: "Permission",
  planModeLabel: "Plan mode",
  modelDescriptions: {
    frontierComplexCoding: "Frontier",
    everydayCoding: "Everyday",
    smallFastCostEfficient: "Small",
    codingOptimized: "Coding",
    ultraFastCoding: "Ultra",
    professionalLongRunning: "Professional"
  }
};
