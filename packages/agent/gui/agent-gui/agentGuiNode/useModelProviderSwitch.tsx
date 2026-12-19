import { useRef, useState } from "react";
import { ConfirmationDialog } from "@tutti-os/ui-system";
import { useTranslation } from "../../i18n/index";
import type { AgentGUIComposerSettingsVM } from "./model/agentGuiNodeTypes";
import { modelProvider } from "./model/modelProvider";

export function useModelProviderSwitch(
  settings: AgentGUIComposerSettingsVM,
  disabled: boolean,
  closeMenu: () => void,
  apply: (value: string) => void
) {
  const { t } = useTranslation();
  const [pending, setPending] = useState<{
    session: string;
    previous: string;
    value: string;
  } | null>(null);
  const accepted = useRef<{
    session: string;
    destinations: Set<string>;
  } | null>(null);
  const session = settings.modelSwitchSessionId;
  const previous =
    settings.selectedModelValue ?? settings.draftSettings.model ?? "default";
  const options = settings.availableModels;
  function applyModelSelection(value: string) {
    const from = modelProvider(previous, options);
    const to = modelProvider(value, options);
    if (
      session &&
      from !== to &&
      !(
        to &&
        accepted.current?.session === session &&
        accepted.current.destinations.has(to)
      )
    ) {
      closeMenu();
      setPending({ session, previous, value });
      return;
    }
    apply(value);
  }
  const choice =
    pending &&
    pending.session === session &&
    pending.previous === previous &&
    !disabled
      ? options.find((option) => option.value === pending.value)
      : undefined;
  const destination = choice && modelProvider(choice.value, options);
  const providerDialog =
    choice && pending ? (
      <ConfirmationDialog
        open
        title={t("agentHost.agentGui.modelProviderSwitch.title")}
        description={t("agentHost.agentGui.modelProviderSwitch.description", {
          name:
            destination ||
            t("agentHost.agentGui.modelProviderSwitch.defaultProvider")
        })}
        cancelLabel={t("agentHost.agentGui.modelProviderSwitch.cancel")}
        confirmLabel={t("agentHost.agentGui.modelProviderSwitch.confirm")}
        onOpenChange={(open) => {
          if (!open) setPending(null);
        }}
        onConfirm={() => {
          if (accepted.current?.session !== pending.session)
            accepted.current = {
              session: pending.session,
              destinations: new Set()
            };
          if (destination && choice.value !== "default")
            accepted.current.destinations.add(destination);
          setPending(null);
          apply(choice.value);
        }}
      />
    ) : null;
  return { applyModelSelection, providerDialog };
}
