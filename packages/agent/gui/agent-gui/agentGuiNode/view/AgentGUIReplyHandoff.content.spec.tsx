import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { AgentGUINodeHostActions } from "../AgentGUINode.types";
import type { AgentGUINodeViewModel } from "../model/agentGuiNodeTypes";
import { buildAgentComposerDraft } from "../model/agentComposerDraft";
import { useAgentGUIDetailHandoff } from "./AgentGUIReplyHandoff";
import {
  AgentHandoffCreationProvider,
  AgentHandoffCreateMenu
} from "./AgentHandoffCreateMenu";
import {
  AgentHandoffDestinationLoader,
  type AgentHandoffTarget
} from "../composer/agentHandoffDestinations";

const sourceDraft = buildAgentComposerDraft({ prompt: "KEEP USER BODY" });
const viewModel = {
  rail: {
    activeConversation: {
      id: "source-session",
      agentTargetId: "local:codex",
      cwd: "/workspace",
      handoffGroupId: "group-1",
      projectPath: "/workspace",
      provider: "codex",
      railSectionKey: "conversations",
      title: "Source",
      titleFallback: "Source"
    },
    activeConversationId: "source-session"
  },
  shell: { workspaceId: "workspace-1" },
  composer: { draftContent: sourceDraft, draftPrompt: "KEEP USER BODY" }
} as unknown as Pick<AgentGUINodeViewModel, "rail" | "shell" | "composer">;

const deepSeek: AgentHandoffTarget = {
  targetId: "deepseek-row",
  agentTargetId: "local:deepseek",
  provider: "codex",
  ref: { kind: "agent-directory", provider: "codex" },
  label: "DeepSeek"
};

const codexSession: AgentHandoffTarget = {
  targetId: "handoff-session:codex-session",
  agentTargetId: "local:codex",
  destinationSessionId: "codex-session",
  provider: "codex",
  ref: { kind: "agent-directory", provider: "codex" },
  label: "Codex"
};

type HandoffHandler = NonNullable<
  AgentGUINodeHostActions["onHandoffConversation"]
>;

function HandoffHarness({
  onHandoff,
  target,
  withQuote
}: {
  onHandoff: HandoffHandler;
  target: AgentHandoffTarget;
  withQuote: boolean;
}) {
  const handoff = useAgentGUIDetailHandoff({
    labels: { untitledConversationTitle: "Untitled" },
    onHandoffConversation: onHandoff,
    sourceTarget: null,
    uiLanguage: "en",
    viewModel
  });
  return (
    <button
      type="button"
      onClick={() =>
        handoff?.(
          target,
          withQuote
            ? {
                id: "reply-1",
                text: "Selected action list",
                type: "quote",
                replyReference: { turnId: "turn-1", messageId: "reply-1" }
              }
            : undefined
        )
      }
    >
      run handoff
    </button>
  );
}

function renderHandoff(target: AgentHandoffTarget, withQuote = true) {
  const onHandoff = vi.fn<HandoffHandler>();
  render(
    <HandoffHarness
      onHandoff={onHandoff}
      target={target}
      withQuote={withQuote}
    />
  );
  fireEvent.click(screen.getByRole("button", { name: "run handoff" }));
  return onHandoff;
}

describe("Handoff content", () => {
  it("creates a clean tab without carrying the user's source draft", async () => {
    const create = vi.fn<HandoffHandler>();
    render(
      <AgentHandoffDestinationLoader.Provider value={async () => []}>
        <AgentHandoffCreationProvider
          targets={[deepSeek]}
          onHandoffConversation={create}
        >
          <AgentHandoffCreateMenu source={viewModel.rail.activeConversation} />
        </AgentHandoffCreationProvider>
      </AgentHandoffDestinationLoader.Provider>
    );
    fireEvent.pointerDown(
      screen.getByRole("button", { name: "New conversation" }),
      { button: 0, ctrlKey: false }
    );
    fireEvent.click(await screen.findByRole("menuitem", { name: "DeepSeek" }));
    expect(create).toHaveBeenCalledWith({
      agentTargetId: "local:deepseek",
      sourceAgentSessionId: "source-session",
      provider: "codex",
      createNewHandoffSession: true,
      userProjectPath: null,
      draftPrompt: ""
    });
  });
  it("transfers only a reference to a new destination", () => {
    const onHandoff = renderHandoff(deepSeek);

    expect(onHandoff).toHaveBeenCalledOnce();
    expect(onHandoff.mock.calls[0]?.[0]).toMatchObject({
      agentTargetId: "local:deepseek",
      draftPrompt: "",
      draftQuote: {
        text: "Selected action list",
        type: "quote",
        replyReference: { turnId: "turn-1", messageId: "reply-1" }
      }
    });
  });

  it("retains the exact destination with no auto instruction", () => {
    const onHandoff = renderHandoff(codexSession);

    expect(onHandoff.mock.calls[0]?.[0]).toMatchObject({
      destinationSessionId: "codex-session",
      draftPrompt: ""
    });
  });

  it("keeps whole-conversation Handoff background-only without the source auto role prompt", () => {
    const onHandoff = renderHandoff(codexSession, false);
    const draftPrompt = onHandoff.mock.calls[0]?.[0].draftPrompt ?? "";

    expect(draftPrompt).toContain("KEEP USER BODY");
    expect(draftPrompt).toContain("Source");
    expect(onHandoff.mock.calls[0]?.[0].draftQuote).toBeUndefined();
  });
});
