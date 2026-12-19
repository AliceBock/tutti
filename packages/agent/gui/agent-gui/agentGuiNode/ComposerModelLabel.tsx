import { cn } from "@tutti-os/ui-system";

export function ComposerModelLabel({
  label,
  sourceSuffix,
  className
}: {
  label: string;
  sourceSuffix?: string;
  className?: string;
}) {
  if (!sourceSuffix) {
    return <span className={cn("min-w-0 truncate", className)}>{label}</span>;
  }
  return (
    <span
      className={cn(
        "flex min-w-0 flex-wrap items-baseline gap-x-1 overflow-hidden",
        className
      )}
      title={label}
    >
      <span className="min-w-0 truncate">
        {label.slice(0, -sourceSuffix.length)}
      </span>
      <span className="max-w-full text-[11px] whitespace-normal text-[var(--agent-gui-text-tertiary)] [overflow-wrap:anywhere]">
        {sourceSuffix}
      </span>
    </span>
  );
}
