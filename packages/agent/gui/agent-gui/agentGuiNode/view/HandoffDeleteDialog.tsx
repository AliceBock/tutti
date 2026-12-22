import { ConfirmationDialog } from "@tutti-os/ui-system";
import { translate } from "../../../i18n";

export function HandoffDeleteDialog({
  id,
  name,
  disabled,
  close,
  confirm
}: {
  id: string;
  name: string;
  disabled?: boolean;
  close: () => void;
  confirm: (id: string) => void;
}) {
  return (
    <ConfirmationDialog
      open
      tone="destructive"
      className="nodrag tsh-desktop-no-drag [-webkit-app-region:no-drag]"
      overlayClassName="nodrag tsh-desktop-no-drag [-webkit-app-region:no-drag]"
      title={translate("agentHost.agentGui.deleteSessionTitle")}
      description={name}
      cancelLabel={translate("common.cancel")}
      confirmLabel={translate("agentHost.agentGui.deleteSessionConfirm")}
      confirmDisabled={disabled}
      onOpenChange={(open) => {
        if (!open) close();
      }}
      onConfirm={() => {
        close();
        confirm(id);
      }}
    />
  );
}
