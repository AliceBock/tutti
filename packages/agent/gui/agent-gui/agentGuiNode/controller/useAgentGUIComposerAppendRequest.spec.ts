import { describe, expect, it } from "vitest";
import {
  appendAgentGUIComposerConnector,
  appendAgentGUIComposerFiles,
  appendAgentGUIComposerPrompt,
  resolveAgentGUIComposerAppendRequest,
  type AgentGUIComposerAppendRequest
} from "./useAgentGUIComposerAppendRequest";
import {
  agentComposerDraftFiles,
  agentComposerDraftConnectors,
  agentComposerDraftPrompt,
  agentComposerDraftQuotes,
  agentComposerDraftToPromptContent,
  appendAgentComposerDraftQuote,
  buildAgentComposerDraft
} from "../model/agentComposerDraft";

const existingFile = {
  id: "existing",
  name: "existing.txt",
  path: "/tmp/existing.txt"
};
const archivedContextFile = {
  id: "archived-context-1",
  mimeType: "text/plain",
  name: "context.txt",
  path: "/tmp/context.txt",
  sizeBytes: 42
};

describe("appendAgentGUIComposerConnector", () => {
  it("selects a connector semantically without changing the typed prompt", () => {
    const draft = buildAgentComposerDraft({ prompt: "Summarize my workspace" });
    const next = appendAgentGUIComposerConnector(draft, "notion");

    expect(agentComposerDraftPrompt(next)).toBe("Summarize my workspace");
    expect(agentComposerDraftConnectors(next)).toEqual([
      { connectorKey: "notion" }
    ]);
    expect(appendAgentGUIComposerConnector(next, "notion")).toBe(next);
    expect(
      agentComposerDraftToPromptContent({ draft: next, skills: [] })
    ).toEqual([
      { type: "text", text: "Summarize my workspace" },
      { type: "connector", connectorKey: "notion" }
    ]);
  });
});

describe("appendAgentGUIComposerFiles", () => {
  it("preserves the public files contract and appends landed attachments", () => {
    const draft = buildAgentComposerDraft({
      files: [existingFile],
      prompt: "Fix this element"
    });
    const next = appendAgentGUIComposerFiles(draft, [archivedContextFile]);

    expect(agentComposerDraftPrompt(next)).toBe("Fix this element");
    expect(agentComposerDraftFiles(next)).toEqual([
      existingFile,
      archivedContextFile
    ]);
  });

  it("deduplicates appended attachments by id", () => {
    const draft = buildAgentComposerDraft({
      files: [archivedContextFile],
      prompt: ""
    });

    expect(
      agentComposerDraftFiles(
        appendAgentGUIComposerFiles(draft, [archivedContextFile])
      )
    ).toEqual([archivedContextFile]);
  });
});

describe("appendAgentGUIComposerPrompt", () => {
  it("appends a host-provided inline mention without creating an attachment", () => {
    const draft = buildAgentComposerDraft({ prompt: "Fix this" });
    const mention =
      "[@a](mention://browser-element/browser-element%3A1?path=%2Ftmp%2Felement.txt&tag=a&workspaceId=workspace-1)";
    const next = appendAgentGUIComposerPrompt(draft, mention);

    expect(agentComposerDraftPrompt(next)).toBe(`Fix this ${mention} `);
    expect(agentComposerDraftFiles(next)).toHaveLength(0);
    expect(appendAgentGUIComposerPrompt(next, mention)).toBe(next);
  });

  it("keeps multiple browser element mentions in one text-only message", () => {
    const first =
      "[@a](mention://browser-element/browser-element%3A1?path=%2Ftmp%2Fa.txt&tag=a&workspaceId=workspace-1)";
    const second =
      "[@div](mention://browser-element/browser-element%3A2?path=%2Ftmp%2Fdiv.txt&tag=div&workspaceId=workspace-1)";
    const withFirst = appendAgentGUIComposerPrompt(
      buildAgentComposerDraft({ prompt: "Review these" }),
      first
    );
    const withBoth = appendAgentGUIComposerPrompt(withFirst, second);

    expect(agentComposerDraftPrompt(withBoth)).toBe(
      `Review these ${first} ${second} `
    );
    expect(
      agentComposerDraftToPromptContent({ draft: withBoth, skills: [] })
    ).toEqual([
      {
        type: "text",
        text: `Review these ${first} ${second}`
      }
    ]);
    expect(agentComposerDraftFiles(withBoth)).toHaveLength(0);
  });

  it("stages a handed-off reply as a quote only in the requested session", () => {
    const quote = {
      id: "reply-2",
      text: "The second answer\nIts supporting evidence",
      type: "quote" as const
    };
    const request = { agentSessionId: "paired-session", quote, sequence: 10 };
    const draftByScopeKey = {
      "session:paired-session": buildAgentComposerDraft({
        prompt: "Check this claim"
      })
    };
    expect(
      resolveAgentGUIComposerAppendRequest({
        activeConversationId: "source-session",
        draftByScopeKey,
        handledSequence: null,
        request
      })
    ).toBeNull();
    const result = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "paired-session",
      draftByScopeKey,
      handledSequence: null,
      request
    });
    expect(result).not.toBeNull();
    expect(agentComposerDraftPrompt(result!.nextDraft)).toBe(
      "Check this claim"
    );
    expect(agentComposerDraftQuotes(result!.nextDraft)).toEqual([quote]);
    expect(
      agentComposerDraftToPromptContent({
        draft: result!.nextDraft,
        skills: []
      })
    ).toEqual([
      { type: "text", text: "Check this claim" },
      { type: "text", text: "> The second answer\n> Its supporting evidence" }
    ]);
  });

  it("writes the quoted reply and the explicit user prompt together", () => {
    const quote = {
      id: "reply-3",
      text: "Apply these four fixes",
      type: "quote" as const
    };
    const request: AgentGUIComposerAppendRequest = {
      agentSessionId: "paired-session",
      prompt: "按引用清单修改，不 commit。",
      quote,
      sequence: 11
    };
    const resolution = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "paired-session",
      draftByScopeKey: {
        "session:paired-session": buildAgentComposerDraft({
          prompt: "Keep this unsent draft"
        })
      },
      handledSequence: null,
      request
    });

    expect(resolution).not.toBeNull();
    expect(agentComposerDraftPrompt(resolution!.nextDraft)).toBe(
      "Keep this unsent draft 按引用清单修改，不 commit。 "
    );
    expect(agentComposerDraftQuotes(resolution!.nextDraft)).toEqual([quote]);
  });

  it("only advances an existing shared reference from a fallback snapshot", () => {
    const manual = {
      type: "quote" as const,
      id: "group-context",
      text: "Repository: example\nCommit SHA: second",
      handoffSharedContext: {
        sharedId: "shared-record",
        revision: 2,
        manual: true
      }
    };
    const automatic = {
      ...manual,
      handoffSharedContext: { sharedId: "shared-record", revision: 2 }
    };
    const fallback = {
      type: "quote" as const,
      id: "group-context",
      text: "Repository: example\nCommit SHA: third",
      handoffSharedContext: { sharedId: "shared-record", revision: 3 }
    };
    const request: AgentGUIComposerAppendRequest = {
      agentSessionId: "paired-session",
      prompt: "",
      sharedContext: fallback,
      sharedContextRefresh: "existing-only",
      sequence: 14
    };
    const withManual = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "paired-session",
      draftByScopeKey: {
        "session:paired-session": appendAgentComposerDraftQuote(
          buildAgentComposerDraft({ prompt: "Keep my draft" }),
          manual
        )
      },
      handledSequence: null,
      request
    });
    const withAutomatic = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "paired-session",
      draftByScopeKey: {
        "session:paired-session": appendAgentComposerDraftQuote(
          buildAgentComposerDraft({ prompt: "Keep my draft" }),
          automatic
        )
      },
      handledSequence: null,
      request: { ...request, sequence: 15 }
    });

    expect(agentComposerDraftPrompt(withManual!.nextDraft)).toBe(
      "Keep my draft"
    );
    expect(agentComposerDraftQuotes(withManual!.nextDraft)).toEqual([
      {
        ...fallback,
        handoffSharedContext: {
          sharedId: "shared-record",
          revision: 3,
          manual: true
        }
      }
    ]);
    expect(agentComposerDraftQuotes(withAutomatic!.nextDraft)).toEqual([
      {
        ...fallback,
        handoffSharedContext: { sharedId: "shared-record", revision: 3 }
      }
    ]);

    const withoutReference = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "paired-session",
      draftByScopeKey: {
        "session:paired-session": buildAgentComposerDraft({
          prompt: "Keep my draft"
        })
      },
      handledSequence: null,
      request: { ...request, sequence: 16 }
    });
    expect(agentComposerDraftQuotes(withoutReference!.nextDraft)).toEqual([]);
  });

  it("advances only an existing manual reference after a delivered target response", () => {
    const fallback = {
      type: "quote" as const,
      id: "group-context",
      text: "Repository: example\nCommit SHA: third",
      handoffSharedContext: { sharedId: "shared-record", revision: 3 }
    };
    const manual = {
      ...fallback,
      text: "Repository: example\nCommit SHA: second",
      handoffSharedContext: {
        sharedId: "shared-record",
        revision: 2,
        manual: true
      }
    };
    const automatic = {
      ...manual,
      handoffSharedContext: { sharedId: "shared-record", revision: 2 }
    };
    const request: AgentGUIComposerAppendRequest = {
      agentSessionId: "paired-session",
      prompt: "",
      sharedContext: fallback,
      sharedContextRefresh: "delivered",
      sequence: 20
    };
    const resolve = (
      draft: ReturnType<typeof buildAgentComposerDraft>,
      sequence: number
    ) =>
      resolveAgentGUIComposerAppendRequest({
        activeConversationId: "paired-session",
        draftByScopeKey: { "session:paired-session": draft },
        handledSequence: null,
        request: { ...request, sequence }
      })!;

    const withManual = resolve(
      appendAgentComposerDraftQuote(
        buildAgentComposerDraft({ prompt: "K" }),
        manual
      ),
      20
    );
    expect(agentComposerDraftQuotes(withManual.nextDraft)).toEqual([
      {
        ...fallback,
        handoffSharedContext: {
          sharedId: "shared-record",
          revision: 3,
          manual: true
        }
      }
    ]);

    const withAutomatic = resolve(
      appendAgentComposerDraftQuote(
        buildAgentComposerDraft({ prompt: "K" }),
        automatic
      ),
      21
    );
    expect(agentComposerDraftQuotes(withAutomatic.nextDraft)).toEqual([]);

    const withoutReference = resolve(
      buildAgentComposerDraft({ prompt: "K" }),
      22
    );
    expect(agentComposerDraftQuotes(withoutReference.nextDraft)).toEqual([]);
  });

  it("clears an automatic reference for an explicitly empty target", () => {
    const request = (sequence: number): AgentGUIComposerAppendRequest => ({
      agentSessionId: "paired-session",
      prompt: "",
      sharedContext: null,
      sharedContextRefresh: "empty",
      sequence
    });
    const resolve = (
      quote: NonNullable<AgentGUIComposerAppendRequest["quote"]>,
      sequence: number
    ) =>
      resolveAgentGUIComposerAppendRequest({
        activeConversationId: "paired-session",
        draftByScopeKey: {
          "session:paired-session": appendAgentComposerDraftQuote(
            buildAgentComposerDraft({ prompt: "K" }),
            quote
          )
        },
        handledSequence: null,
        request: request(sequence)
      })!;

    const automatic = {
      type: "quote" as const,
      id: "group-context",
      text: "shared",
      handoffSharedContext: { sharedId: "group-1", revision: 3 }
    };
    const manual = {
      ...automatic,
      handoffSharedContext: { ...automatic.handoffSharedContext, manual: true }
    };
    expect(agentComposerDraftQuotes(resolve(automatic, 40).nextDraft)).toEqual(
      []
    );
    expect(agentComposerDraftQuotes(resolve(manual, 41).nextDraft)).toEqual([
      manual
    ]);
  });

  it("keeps an existing reference when no trusted shared update exists", () => {
    const automatic = {
      type: "quote" as const,
      id: "group-context",
      text: "shared",
      handoffSharedContext: { sharedId: "group-1", revision: 3 }
    };
    const resolved = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "paired-session",
      draftByScopeKey: {
        "session:paired-session": appendAgentComposerDraftQuote(
          buildAgentComposerDraft({ prompt: "K" }),
          automatic
        )
      },
      handledSequence: null,
      request: {
        agentSessionId: "paired-session",
        prompt: "",
        sharedContext: null,
        sharedContextRefresh: "keep",
        sequence: 42
      }
    })!;
    expect(agentComposerDraftQuotes(resolved.nextDraft)).toEqual([automatic]);
  });

  it("routes a connector selection to the exact active draft once", () => {
    const request: AgentGUIComposerAppendRequest = {
      agentSessionId: "session-1",
      connectorKey: "notion",
      sequence: 9
    };
    const resolved = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "session-1",
      draftByScopeKey: {
        "session:session-1": buildAgentComposerDraft({ prompt: "Keep me" })
      },
      handledSequence: null,
      request
    });

    expect(agentComposerDraftPrompt(resolved!.nextDraft)).toBe("Keep me");
    expect(agentComposerDraftConnectors(resolved!.nextDraft)).toEqual([
      { connectorKey: "notion" }
    ]);
    expect(
      resolveAgentGUIComposerAppendRequest({
        activeConversationId: "session-1",
        draftByScopeKey: { "session:session-1": resolved!.nextDraft },
        handledSequence: 9,
        request
      })
    ).toBeNull();
  });

  it("waits for the exact target session before appending a routed prompt", () => {
    const request: AgentGUIComposerAppendRequest = {
      agentSessionId: "source-session",
      prompt: "Modify the managed issue",
      sequence: 8
    };

    expect(
      resolveAgentGUIComposerAppendRequest({
        activeConversationId: "other-session",
        draftByScopeKey: {
          "session:other-session": buildAgentComposerDraft({
            prompt: "Keep this draft"
          })
        },
        handledSequence: null,
        request
      })
    ).toBeNull();

    const resolved = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "source-session",
      draftByScopeKey: {
        "session:source-session": buildAgentComposerDraft({
          prompt: "Existing source draft"
        })
      },
      handledSequence: null,
      request
    });
    expect(agentComposerDraftPrompt(resolved!.nextDraft)).toBe(
      "Existing source draft Modify the managed issue "
    );
  });

  it("keeps legacy external file requests as draft attachments", () => {
    const request: AgentGUIComposerAppendRequest = {
      files: [archivedContextFile],
      sequence: 6
    };

    const resolved = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "session-1",
      draftByScopeKey: {
        "session:session-1": buildAgentComposerDraft({ prompt: "Keep me" })
      },
      handledSequence: null,
      request
    });

    expect(agentComposerDraftPrompt(resolved!.nextDraft)).toBe("Keep me");
    expect(agentComposerDraftFiles(resolved!.nextDraft)).toEqual([
      archivedContextFile
    ]);
  });

  it("resolves each request sequence once against the active draft scope", () => {
    const initialDraft = buildAgentComposerDraft({ prompt: "Keep me" });
    const browserElementMention =
      "[@a](mention://browser-element/browser-element%3A1?path=%2Ftmp%2Fbrowser-element.txt&tag=a&workspaceId=workspace-1)";
    const request: AgentGUIComposerAppendRequest = {
      prompt: browserElementMention,
      sequence: 7
    };

    const resolved = resolveAgentGUIComposerAppendRequest({
      activeConversationId: "session-1",
      draftByScopeKey: { "session:session-1": initialDraft },
      handledSequence: null,
      request
    });

    expect(resolved?.draftKey).toBe("session:session-1");
    expect(agentComposerDraftPrompt(resolved!.nextDraft)).toContain(
      "mention://browser-element/"
    );
    expect(agentComposerDraftFiles(resolved!.nextDraft)).toHaveLength(0);
    expect(
      agentComposerDraftToPromptContent({
        draft: resolved!.nextDraft,
        skills: []
      })
    ).toEqual([
      expect.objectContaining({
        type: "text",
        text: expect.stringContaining("mention://browser-element/")
      })
    ]);
    expect(
      resolveAgentGUIComposerAppendRequest({
        activeConversationId: "session-1",
        draftByScopeKey: { "session:session-1": resolved!.nextDraft },
        handledSequence: 7,
        request
      })
    ).toBeNull();
  });
});
