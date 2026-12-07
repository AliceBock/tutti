/**
 * Normalizes a value emitted by the permission select.
 *
 * Radix can emit an empty value while a controlled select closes and restores
 * focus. That is transient UI state, not a user request to clear permissions.
 */
export function normalizePermissionModeSelection(
  permissionModeId: string
): string | null {
  const normalized = permissionModeId.trim();
  return normalized || null;
}

/**
 * Maps a permission-mode dropdown selection onto a settings patch.
 *
 * Plan mode is no longer a dropdown option — it is an independent toggle
 * surfaced via Shift+Tab and the plan badge. The caller-provided option
 * decides whether selecting a permission mode also clears plan mode.
 */
export function permissionModeSelectionPatch(
  permissionModeId: string,
  options: { clearsPlanMode: boolean }
): { permissionModeId: string; planMode?: boolean } {
  return options.clearsPlanMode
    ? { permissionModeId, planMode: false }
    : { permissionModeId };
}

/**
 * Decides whether the composer's permission-mode control should be disabled.
 *
 * Permission mode changes remain editable while a turn is running (deferred to
 * the next turn or applied live depending on the runtime); only the brief
 * prompt-submission race disables the control.
 */
export function resolvePermissionModeControlsDisabled(options: {
  isSendingTurn: boolean;
  isSubmittingPrompt: boolean;
  showStopButton: boolean;
}): boolean {
  return options.isSubmittingPrompt;
}

/**
 * Decides whether the composer's model / reasoning / speed picker should be
 * disabled.
 *
 * Users can adjust model, reasoning effort, and speed while a turn is running
 * (applied live or on the next turn depending on the runtime); only the brief
 * prompt-submission race disables the picker.
 */
export function resolveModelReasoningControlsDisabled(options: {
  isSendingTurn: boolean;
  isSubmittingPrompt: boolean;
  showStopButton: boolean;
}): boolean {
  return options.isSubmittingPrompt;
}
