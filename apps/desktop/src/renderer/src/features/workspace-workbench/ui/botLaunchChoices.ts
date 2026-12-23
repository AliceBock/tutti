import type { BotSaveInput } from "@tutti-os/client-tuttid-ts";

export type BotLaunchChoices = Pick<
  BotSaveInput,
  "model" | "reasoningEffort" | "speed"
>;

// The portable subset of Orca's botLaunchSeedOptions at 71bed6c5.
// Orca stores explicit choices and leaves omitted choices on agent defaults.
export function orcaLaunchChoices(descriptor: {
  model?: unknown;
  reasoningEffort?: unknown;
  launch?: { model?: unknown; options?: Record<string, unknown> } | null;
}): BotLaunchChoices {
  const { launch } = descriptor;
  const text = (value: unknown) =>
    typeof value === "string" ? value.trim() : undefined;
  if (!launch) {
    return {
      model: text(descriptor.model),
      reasoningEffort: text(descriptor.reasoningEffort),
      speed: undefined
    };
  }
  const fastMode = launch.options?.fastMode;
  return {
    model: text(launch.model),
    reasoningEffort: text(launch.options?.effort),
    speed:
      fastMode === "true"
        ? "fast"
        : fastMode === "false"
          ? "standard"
          : undefined
  };
}
