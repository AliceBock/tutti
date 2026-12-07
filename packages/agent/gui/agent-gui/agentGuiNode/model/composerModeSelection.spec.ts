import { describe, expect, it } from "vitest";
import {
  normalizePermissionModeSelection,
  permissionModeSelectionPatch,
  resolveModelReasoningControlsDisabled,
  resolvePermissionModeControlsDisabled
} from "./composerModeSelection";

describe("normalizePermissionModeSelection", () => {
  it("rejects transient empty select values instead of clearing permission", () => {
    expect(normalizePermissionModeSelection("")).toBeNull();
    expect(normalizePermissionModeSelection("   ")).toBeNull();
  });

  it("normalizes a real permission mode id", () => {
    expect(normalizePermissionModeSelection(" full-access ")).toBe(
      "full-access"
    );
  });
});

describe("permissionModeSelectionPatch", () => {
  it("clears plan mode for mutually-exclusive providers (claude-code)", () => {
    expect(
      permissionModeSelectionPatch("acceptEdits", { clearsPlanMode: true })
    ).toEqual({
      permissionModeId: "acceptEdits",
      planMode: false
    });
  });

  it("leaves plan mode intact for independent providers (codex)", () => {
    expect(
      permissionModeSelectionPatch("read-only", { clearsPlanMode: false })
    ).toEqual({
      permissionModeId: "read-only"
    });
  });
});

describe("resolvePermissionModeControlsDisabled", () => {
  it("stays enabled while a turn is actively running", () => {
    expect(
      resolvePermissionModeControlsDisabled({
        isSendingTurn: true,
        isSubmittingPrompt: false,
        showStopButton: true
      })
    ).toBe(false);
  });

  it("blocks the brief prompt-submission race", () => {
    expect(
      resolvePermissionModeControlsDisabled({
        isSendingTurn: false,
        isSubmittingPrompt: true,
        showStopButton: false
      })
    ).toBe(true);
  });

  it("stays enabled while waiting or interrupting turns are represented by the stop control", () => {
    expect(
      resolvePermissionModeControlsDisabled({
        isSendingTurn: false,
        isSubmittingPrompt: false,
        showStopButton: true
      })
    ).toBe(false);
  });

  it("enables permission changes once no turn is in flight", () => {
    expect(
      resolvePermissionModeControlsDisabled({
        isSendingTurn: false,
        isSubmittingPrompt: false,
        showStopButton: false
      })
    ).toBe(false);
  });
});

describe("resolveModelReasoningControlsDisabled", () => {
  it("stays enabled while a turn is actively running", () => {
    expect(
      resolveModelReasoningControlsDisabled({
        isSendingTurn: true,
        isSubmittingPrompt: false,
        showStopButton: true
      })
    ).toBe(false);
  });

  it("blocks only during prompt submission", () => {
    expect(
      resolveModelReasoningControlsDisabled({
        isSendingTurn: false,
        isSubmittingPrompt: true,
        showStopButton: false
      })
    ).toBe(true);
  });
});
