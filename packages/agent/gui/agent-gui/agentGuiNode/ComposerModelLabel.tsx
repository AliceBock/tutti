import { Badge, cn } from "@tutti-os/ui-system";
import { translate } from "../../i18n/index";
import type { ModelDisplayLabel } from "./model/modelDisplayLabel";

export function ComposerModelLabel({
  label,
  source,
  className
}: {
  label: string;
  source?: ModelDisplayLabel["modelSource"];
  className?: string;
}) {
  if (!source) {
    return <span className={cn("min-w-0 truncate", className)}>{label}</span>;
  }
  return (
    <span
      className={cn(
        "flex min-w-0 flex-wrap items-center gap-x-1.5 overflow-hidden",
        className
      )}
      title={label}
    >
      <Badge
        variant="accent"
        className="h-auto max-w-full px-1.5 py-0.5 text-xs font-medium leading-tight whitespace-normal [overflow-wrap:anywhere]"
      >
        {translate("agentHost.agentGui.modelSourceBadge", {
          name: source.name
        })}
      </Badge>
      <span className="min-w-0 truncate">{source.model}</span>
    </span>
  );
}
