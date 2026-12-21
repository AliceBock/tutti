import type { HandoffSharedSnapshot } from "@tutti-os/client-tuttid-ts";

export type DesktopHandoffTargetSharedState = "commit" | "delivered" | "empty";

export function desktopHandoffTargetSharedState(
  snapshot: HandoffSharedSnapshot | undefined
): DesktopHandoffTargetSharedState {
  if (snapshot?.commit) return "commit";
  if (snapshot?.delivered) return "delivered";
  return "empty";
}
