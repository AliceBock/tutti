export const enAgentGuiComposer = {
  botRunning: "Running",
  botFullAccess: "Full Access",
  botProjectWrite: "Project writes",
  botReadOnly: "Read-only",
  botCanceled: "Canceled",
  botCancel: "Cancel Bot call",
  botCancelFailed: "Could not cancel the Bot call",
  botCallFailed:
    "Bot call failed. Check the selected Bot, references, and Agent setup.",
  copyBotReference: "Copy reference for Bot",
  sessionOrchestrator: {
    name: "Orchestrator",
    configure: "Configure Orchestrator",
    planner: "Plan",
    executor: "Execute",
    reviewer: "Review",
    agent: "Agent",
    default: "Default",
    loading: "Loading…",
    invalid: "Unavailable model or effort. Select again or reset.",
    storageError: "Unable to save configuration",
    refresh: "Refresh models",
    refreshFailed: "Could not load models. Refresh or select another Agent.",
    reset: "Reset",
    cancel: "Cancel",
    save: "Save combination",
    hint: "The current agent handles routine tasks directly. Complex work goes to the executor and independent reviews to the reviewer. You can specify a model."
  },
  modelProviderSwitch: {
    title: "Switch model provider?",
    description:
      "Your next message may send this conversation’s history to {{name}}. Only this conversation will change.",
    confirm: "Switch provider",
    cancel: "Cancel",
    defaultProvider: "the default provider"
  },
  loadingOptions: "Loading…",
  composerOptionsLoadFailed: "Configuration failed to load",
  composerOptionsRetry: "Retry",
  composerOptionsRetryTooltip:
    "Unable to load shared Agent information. Click to retry",
  sendFailed: "The message could not be sent.",
  returnToConversation: "Back to conversation",
  continueAnswering: "Continue answering",
  inheritedUnavailable: "Inherited / unavailable",
  modelConsumptionSpeedLabel: "Consumption rate",
  modelConsumptionMultiplierSuffix: "multiplier"
};
