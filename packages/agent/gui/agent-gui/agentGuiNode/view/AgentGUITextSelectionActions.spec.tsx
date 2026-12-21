// @vitest-environment jsdom

import "@testing-library/jest-dom/vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import type { AgentGUIAgentTarget } from "../../../types";
import {
  activeAgentGUITextSelection,
  AgentGUITextSelectionActions,
  readAgentGUITextSelection
} from "./AgentGUITextSelectionActions";

function selectMessageText(root: HTMLElement) {
  const message = screen.getByTestId("message-text");
  const range = document.createRange();
  range.selectNodeContents(message);
  Object.defineProperty(range, "getBoundingClientRect", {
    value: () => ({
      bottom: 120,
      height: 20,
      left: 100,
      right: 260,
      top: 100,
      width: 160,
      x: 100,
      y: 100,
      toJSON: () => ({})
    })
  });
  const selection = window.getSelection();
  selection?.removeAllRanges();
  selection?.addRange(range);
  return readAgentGUITextSelection(root);
}

function renderActions(
  onAskInSide?: (text: string) => void,
  handoff?: React.ComponentProps<typeof AgentGUITextSelectionActions>["handoff"]
) {
  const onAddToConversation = vi.fn();
  const onDismiss = vi.fn();
  const { container } = render(
    <div data-testid="timeline-root">
      <span data-testid="message-text">Selected answer text</span>
    </div>
  );
  const snapshot = selectMessageText(
    container.firstElementChild as HTMLElement
  );
  expect(snapshot).not.toBeNull();
  snapshot!.agentSessionId = "source-session";
  render(
    <AgentGUITextSelectionActions
      labels={{
        addToConversation: "Add to conversation",
        askInSide: "Ask in Side chat"
      }}
      snapshot={snapshot!}
      portalTarget={document.body}
      handoff={handoff}
      onAddToConversation={onAddToConversation}
      onAskInSide={onAskInSide}
      onDismiss={onDismiss}
    />
  );
  return { onAddToConversation, onDismiss };
}

describe("AgentGUITextSelectionActions", () => {
  beforeAll(() => {
    Object.defineProperties(HTMLElement.prototype, {
      hasPointerCapture: { configurable: true, value: () => false },
      releasePointerCapture: { configurable: true, value: () => undefined },
      setPointerCapture: { configurable: true, value: () => undefined }
    });
  });

  it("routes selected transcript text to the main conversation or Side", () => {
    const onAskInSide = vi.fn();
    const { onAddToConversation, onDismiss } = renderActions(onAskInSide);
    const toolbar = screen.getByRole("toolbar");
    expect(toolbar).toHaveClass("t-dropdown");
    expect(
      screen.getByRole("button", { name: "Add to conversation" })
    ).toHaveAttribute("data-slot", "button");
    expect(
      screen.getByRole("button", { name: "Ask in Side chat" })
    ).toHaveClass("border-0", "border-l");

    fireEvent.click(
      screen.getByRole("button", { name: "Add to conversation" })
    );
    expect(onAddToConversation).toHaveBeenCalledWith("Selected answer text");
    expect(onDismiss).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByRole("button", { name: "Ask in Side chat" }));
    expect(onAskInSide).toHaveBeenCalledWith("Selected answer text");
  });

  it("transfers only the locked excerpt to the chosen Handoff target", async () => {
    const onSelect = vi.fn();
    const target: AgentGUIAgentTarget = {
      targetId: "deepseek-row",
      agentTargetId: "local:deepseek",
      provider: "codex",
      ref: { kind: "agent-directory", provider: "codex" },
      label: "DeepSeek"
    };
    const { onDismiss } = renderActions(undefined, {
      labels: {
        action: "Transfer selection",
        menu: "Choose an agent",
        self: "My Agent",
        shared: "Shared Agent",
        tooltip: "Transfer selection"
      },
      onSelect,
      sourceTarget: null,
      targets: [target]
    });

    const trigger = screen.getByRole("button", { name: "Transfer selection" });
    fireEvent.pointerDown(trigger, {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });
    const option = await screen.findByRole("menuitem", { name: "DeepSeek" });
    fireEvent.click(option);

    expect(onSelect).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ targetId: "deepseek-row" }),
      "Selected answer text",
      "source-session"
    );
    expect(onDismiss).toHaveBeenCalled();
  });

  it("releases the locked selection when the Handoff menu is cancelled", async () => {
    const onSelect = vi.fn();
    const { onDismiss } = renderActions(undefined, {
      labels: {
        action: "Transfer selection",
        menu: "Choose an agent",
        self: "My Agent",
        shared: "Shared Agent",
        tooltip: "Transfer selection"
      },
      onSelect,
      sourceTarget: null,
      targets: [
        {
          targetId: "deepseek-row",
          agentTargetId: "local:deepseek",
          provider: "codex",
          ref: { kind: "agent-directory", provider: "codex" },
          label: "DeepSeek"
        }
      ]
    });

    fireEvent.pointerDown(
      screen.getByRole("button", { name: "Transfer selection" }),
      { button: 0, ctrlKey: false, pointerType: "mouse" }
    );
    await screen.findByRole("menuitem", { name: "DeepSeek" });
    fireEvent.keyDown(document, { key: "Escape" });

    await waitFor(() => expect(onDismiss).toHaveBeenCalled());
    expect(onSelect).not.toHaveBeenCalled();
  });

  it("invalidates a selection snapshot captured in another session", () => {
    const snapshot = {
      agentSessionId: "session-a",
      left: 0,
      text: "Selected answer text",
      top: 0
    };
    expect(activeAgentGUITextSelection(snapshot, "session-b")).toBeNull();
    expect(activeAgentGUITextSelection(snapshot, "session-a")).toBe(snapshot);
    expect(
      activeAgentGUITextSelection({ ...snapshot, agentSessionId: null }, null)
    ).not.toBeNull();
  });

  it("hides the Side action when the exact live conversation lacks Side support", () => {
    renderActions();

    expect(
      screen.getByRole("button", { name: "Add to conversation" })
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Ask in Side chat" })
    ).toBeNull();
  });

  it("ignores selections outside the transcript", () => {
    const root = document.createElement("div");
    const outside = document.createTextNode("outside");
    document.body.append(root, outside);
    const range = document.createRange();
    range.selectNode(outside);
    window.getSelection()?.removeAllRanges();
    window.getSelection()?.addRange(range);

    expect(readAgentGUITextSelection(root)).toBeNull();
  });
});
