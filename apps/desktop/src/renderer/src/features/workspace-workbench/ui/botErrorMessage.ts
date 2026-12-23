import { normalizeTuttidError } from "@tutti-os/client-tuttid-ts";

export function botErrorMessageKey(error: unknown) {
  if (error instanceof Error && error.message === "bot_skill_file_invalid") {
    return "bots.invalidSkillFile";
  }
  const reason = normalizeTuttidError(error)?.reason;
  switch (reason) {
    case "bot_full_access_confirmation_required":
      return "bots.errors.fullAccessConfirmation";
    case "bot_permission_conflict":
      return "bots.errors.permissionConflict";
    case "bot_permission_ceiling":
      return "bots.errors.permissionCeiling";
    case "bot_permission_unsupported":
      return "bots.errors.permissionUnsupported";
    case "bot_source_project_write_required":
      return "bots.errors.sourceProjectWriteRequired";
    case "bot_source_full_access_required":
      return "bots.errors.sourceFullAccessRequired";
    case "bot_runtime_setup_required":
      return "bots.runtimeHelp.setup";
    case "bot_runtime_isolation_unverified":
      return "bots.runtimeHelp.native-memory";
    case "bot_web_search_unavailable":
      return "bots.webSearchError";
    case "bot_not_found":
      return "bots.errors.notFound";
    case "bot_conflict":
      return "bots.errors.conflict";
    default:
      return "bots.error";
  }
}
