import type { BotClient } from "@tutti-os/client-tuttid-ts";

type ExperienceResult = Awaited<ReturnType<BotClient["experience"]>>;

interface BotExperienceSearch {
  query: string;
  result?: ExperienceResult;
}

type SearchAction =
  | { type: "queryChanged"; query: string }
  | { type: "resolved"; query: string; result: ExperienceResult };

export function reduceBotExperienceSearch(
  search: BotExperienceSearch,
  action: SearchAction
): BotExperienceSearch {
  if (action.type === "queryChanged") {
    return { query: action.query };
  }
  if (action.query !== search.query) {
    return search;
  }
  return { query: action.query, result: action.result };
}
