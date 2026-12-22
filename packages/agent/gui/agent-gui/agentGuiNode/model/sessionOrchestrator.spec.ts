import { describe, expect, it } from "vitest";
import {
  prepareOrchestratedPrompt,
  roleChoices,
  type SessionOrchestrator
} from "./sessionOrchestrator";

const planner = {
  agentTargetId: "local:one",
  model: "plan-model",
  reasoningEffort: "medium"
};
const profile: SessionOrchestrator = {
  planner,
  executor: { ...planner, model: "code-model", reasoningEffort: "high" },
  reviewer: {
    agentTargetId: "extension:two",
    model: "account::review-model",
    reasoningEffort: ""
  }
};

describe("session Orchestrator", () => {
  it.each([
    "把刚才的方案落到仓库里",
    "先只找出会导致回归的改动",
    "别急着写代码，聊聊取舍"
  ])(
    "leaves intent to the planner and preserves the original input: %s",
    (text) => {
      const input = [{ type: "text" as const, text }];
      const result = prepareOrchestratedPrompt(input, undefined, {
        orchestrator: { profile, targetId: "local:one" },
        requiredSettingsPatch: { browserUse: false }
      });
      expect(result.options?.requiredSettingsPatch).toEqual({
        model: "plan-model",
        reasoningEffort: "medium",
        browserUse: false
      });
      expect(result.displayPrompt).toBe(text);
      const instruction = result.content[1];
      if (instruction?.type !== "text") throw new Error("missing instruction");
      expect(instruction.text).toContain(
        "--child-role execute --agent-id local:one"
      );
      expect(instruction.text).toContain(
        "--child-role review --agent-id extension:two"
      );
      expect(instruction.text).toContain("native subagent");
      expect(instruction.text).toContain("agent wait");
      expect(instruction.text).not.toContain("Do not use a native subagent");
      expect(result.content[0]).toEqual(input[0]);
      expect(result.content[1]).toMatchObject({
        text: expect.stringContaining(
          "--agent-id local:one --model code-model --reasoning-effort high"
        )
      });
      expect(result.content[1]).toMatchObject({
        text: expect.stringContaining(
          "--agent-id extension:two --model account::review-model"
        )
      });
    }
  );
  it("never switches the local provider to a foreign planning model, or decorates native commands", () => {
    const options = { orchestrator: { profile, targetId: "extension:two" } };
    const result = prepareOrchestratedPrompt(
      [{ type: "text", text: "Discuss" }],
      "chip",
      options
    );
    expect(result.options?.requiredSettingsPatch).toBeUndefined();
    expect(result.displayPrompt).toBe("chip");
    expect(result.content[1]).toMatchObject({
      text: expect.stringContaining("--agent-id local:one --model plan-model")
    });
    const native = [{ type: "text" as const, text: "/compact" }];
    expect(
      prepareOrchestratedPrompt(native, undefined, options).content
    ).toEqual(native);
    expect(
      prepareOrchestratedPrompt(native, undefined, undefined).options
    ).toBeUndefined();
  });
  it("only uses published catalog ids, labels and the selected model's effort list", () => {
    const low = { value: "low", label: "Low" };
    const options = {
      models: [
        { value: "m", label: "Actual model" },
        { value: "unknown", label: "Phantom", requested: true }
      ],
      reasoningEfforts: [{ value: "high", label: "High" }],
      reasoningOptionsByModel: { m: { options: [low], defaultValue: "low" } },
      effectiveSettings: { model: "m", reasoningEffort: "high" }
    };
    const choices = roleChoices(options, "m");
    expect(choices.models).toEqual([{ value: "m", label: "Actual model" }]);
    expect(choices.efforts).toEqual([low]);
    expect(choices.defaultEffort).toBe("low");
  });
});
