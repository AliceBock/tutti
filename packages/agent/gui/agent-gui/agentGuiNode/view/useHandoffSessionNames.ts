import { useMemo } from "react";
import { useEngineSelector } from "../../../shared/engine/useEngineSelector";

type Names = { shortName?: string; task?: string };
const changed = "tutti-handoff-names-changed";

function subscribe(refresh: () => void) {
  window.addEventListener("storage", refresh);
  window.addEventListener(changed, refresh);
  return () => {
    window.removeEventListener("storage", refresh);
    window.removeEventListener(changed, refresh);
  };
}

function parse(raw: string | null): Map<string, Names> {
  try {
    const names = new Map<string, Names>();
    if (raw)
      for (const [id, item] of JSON.parse(raw)) {
        if (typeof id === "string" && item)
          names.set(id, {
            shortName:
              typeof item.shortName === "string" ? item.shortName : undefined,
            task: typeof item.task === "string" ? item.task : undefined
          });
      }
    return names;
  } catch {
    return new Map();
  }
}

// Labels are local presentation preferences. Session IDs outlive changes to a group's root.
export function useHandoffSessionNames(workspaceId: string) {
  const key = "tutti:handoff-names:v1:" + workspaceId;
  const store = useMemo(
    () => ({
      subscribe,
      getSnapshot() {
        try {
          return window.localStorage.getItem(key);
        } catch {
          return null;
        }
      }
    }),
    [key]
  );
  const names = useEngineSelector(store, parse);
  function save(ids: string[], field: keyof Names, value: string) {
    const next = parse(store.getSnapshot());
    for (const id of ids) {
      const names = { ...next.get(id), [field]: value.trim() || undefined };
      if (names.shortName || names.task) next.set(id, names);
      else next.delete(id);
    }
    try {
      window.localStorage.setItem(key, JSON.stringify([...next]));
    } catch {
      return false;
    }
    window.dispatchEvent(new Event(changed));
    return true;
  }
  return { names, save };
}
