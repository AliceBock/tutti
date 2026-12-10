// @vitest-environment jsdom

import "@testing-library/jest-dom/vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { translate } from "../../../i18n";
import { WorkspaceNodeWindow } from "../../shared/WorkspaceNodeWindow";
import {
  buildAgentComposerDraft,
  agentComposerDraftQuotes,
  projectAgentComposerDraftSubmission
} from "../model/agentComposerDraft";
import { useComposerDraftQuoteActions } from "./useComposerDraftQuoteActions";
import { describe, expect, it, vi } from "vitest";
import { ComposerDraftAttachments } from "./ComposerDraftAttachments";

describe("ComposerDraftAttachments", () => {
  it("groups mixed attachment types into one measured row", () => {
    render(
      <ComposerDraftAttachments
        draftImages={[
          {
            id: "image-1",
            name: "selection.png",
            mimeType: "image/png",
            previewUrl: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB"
          }
        ]}
        draftLargeTexts={[]}
        draftQuotes={[
          { type: "quote", id: "quote-1", text: "First selection" }
        ]}
        removeLabel="Remove reference"
        onRemoveImage={vi.fn()}
        onRemoveLargeText={vi.fn()}
        onExpandLargeText={vi.fn()}
        onRemoveQuotes={vi.fn()}
      />
    );

    const wrapper = screen.getByTestId("agent-gui-composer-attachment-drafts");
    expect(wrapper.children).toHaveLength(2);
    expect(wrapper).toContainElement(
      screen.getByTestId("agent-gui-composer-quote-drafts")
    );
    expect(wrapper).toContainElement(
      screen.getByTestId("agent-gui-composer-image-drafts")
    );
  });

  it("renders selected transcript text as a removable annotation with previews", async () => {
    const onRemoveQuotes = vi.fn();
    render(
      <ComposerDraftAttachments
        draftImages={[]}
        draftLargeTexts={[]}
        draftQuotes={[
          { type: "quote", id: "quote-1", text: "First selection" },
          { type: "quote", id: "quote-2", text: "Second selection" }
        ]}
        removeLabel="Remove reference"
        onRemoveImage={vi.fn()}
        onRemoveLargeText={vi.fn()}
        onExpandLargeText={vi.fn()}
        onRemoveQuotes={onRemoveQuotes}
      />
    );

    expect(
      screen.getByTestId("agent-gui-composer-quote-drafts")
    ).toHaveTextContent("2 selected file snippets");
    const previewTrigger = screen.getByRole("button", {
      name: "2 selected file snippets"
    });
    const removeButton = screen.getByRole("button", {
      name: "Remove reference"
    });
    expect(previewTrigger).not.toContainElement(removeButton);
    fireEvent.click(previewTrigger);
    const preview = await screen.findByTestId(
      "agent-gui-composer-quote-preview"
    );
    expect(preview).toHaveAttribute("data-slot", "popover-content");
    expect(preview).toHaveAttribute("tabindex", "0");
    expect(preview).toHaveClass("overflow-y-auto", "overscroll-contain");
    expect(preview).toHaveTextContent("“First selection”“Second selection”");
    fireEvent.keyDown(preview, { key: "Escape" });
    await waitFor(() =>
      expect(
        screen.queryByTestId("agent-gui-composer-quote-preview")
      ).toBeNull()
    );
    expect(previewTrigger).toHaveFocus();
    fireEvent.click(removeButton);
    expect(onRemoveQuotes).toHaveBeenCalledOnce();
  });
});

it("trims only the attributed excerpt and keeps the original and user request separate", async () => {
  const request = "先复核这个原因";
  const detail = "可以合入 main 吗？";
  const removed = "需要我帮你改吗？";
  const original = detail + "\n" + removed;
  const source = {
    agentLabel: "DSH",
    agentSessionId: "source-session",
    agentTargetId: "extension:dsh",
    title: "Root cause",
    workspaceId: "workspace-1"
  };
  const onLinkAction = vi.fn();
  let submission:
    | ReturnType<typeof projectAgentComposerDraftSubmission>
    | undefined;

  function DestinationComposer() {
    const [draft, setDraft] = useState(() =>
      buildAgentComposerDraft({
        prompt: request,
        quotes: [{ type: "quote", id: "reply", text: original, source }]
      })
    );
    const { trimDraftQuote } = useComposerDraftQuoteActions(
      "destination-session",
      (_scope, update) => {
        const next = update(draft);
        setDraft(next);
        return next;
      }
    );
    return (
      <>
        <ComposerDraftAttachments
          draftImages={[]}
          draftLargeTexts={[]}
          draftQuotes={agentComposerDraftQuotes(draft)}
          removeLabel="Remove reference"
          onRemoveImage={vi.fn()}
          onRemoveLargeText={vi.fn()}
          onExpandLargeText={vi.fn()}
          onRemoveQuotes={vi.fn()}
          onTrimQuote={trimDraftQuote}
          onLinkAction={onLinkAction}
        />
        <button
          type="button"
          onClick={() => {
            submission = projectAgentComposerDraftSubmission({
              draft,
              skills: []
            });
          }}
        >
          Send
        </button>
      </>
    );
  }

  render(
    <WorkspaceNodeWindow
      appearance="embedded"
      bodyClassName="nodrag"
      desktopSize={{ width: 800, height: 600 }}
      height={600}
      hideHeader
      kind="agentGui"
      minSize={{ width: 320, height: 240 }}
      nodeId="destination-session"
      onClose={vi.fn()}
      onResize={vi.fn()}
      position={{ x: 0, y: 0 }}
      title="Destination"
      width={800}
    >
      <DestinationComposer />
    </WorkspaceNodeWindow>
  );
  const attribution = translate("agentHost.agentGui.handoffReplyAttribution", {
    agent: source.agentLabel
  });
  fireEvent.click(screen.getByRole("button", { name: attribution }));
  const quote = await screen.findByLabelText<HTMLTextAreaElement>(
    translate("agentHost.agentGui.handoffReplyTrimLabel")
  );
  expect(quote).toHaveValue(original);
  quote.focus();
  quote.setSelectionRange(detail.length, original.length);
  fireEvent.select(quote);
  const trim = screen.getByRole("button", {
    name: translate("agentHost.agentGui.handoffReplyTrimSelection")
  });
  expect(trim).toBeEnabled();
  expect(fireEvent.mouseDown(trim)).toBe(false);
  quote.setSelectionRange(detail.length, detail.length);
  fireEvent.click(trim);
  expect(quote).toHaveValue(detail);
  const originalToggle = screen.getByText(
    translate("agentHost.agentGui.handoffReplyViewOriginal")
  );
  expect(originalToggle.closest("details")).toHaveTextContent(removed);
  fireEvent.click(
    screen.getByRole("button", {
      name: translate("agentHost.agentGui.handoffReplyOpenSource")
    })
  );
  expect(onLinkAction).toHaveBeenCalledWith(
    expect.objectContaining({
      type: "open-agent-session",
      workspaceId: source.workspaceId,
      agentSessionId: source.agentSessionId
    })
  );
  fireEvent.keyDown(quote, { key: "Escape" });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  expect(submission?.content).toEqual([
    { type: "text", text: request },
    { type: "text", text: expect.stringContaining(attribution) }
  ]);
  const quoteBlock = submission?.content[1];
  expect(quoteBlock?.type === "text" && quoteBlock.text).toContain(
    "> " + detail
  );
  expect(quoteBlock?.type === "text" && quoteBlock.text).not.toContain(removed);
  expect(submission?.displayPrompt).toContain(
    "mention://agent-session/source-session?"
  );
  expect(submission?.displayPrompt).not.toContain(removed);
});
