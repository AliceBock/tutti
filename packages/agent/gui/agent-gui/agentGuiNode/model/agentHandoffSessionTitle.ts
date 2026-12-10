export function handoffSessionTitleSuffix(ordinal?: number): string {
  return ordinal !== undefined && ordinal > 1 ? ` (${ordinal - 1})` : "";
}
