import { existsSync } from "node:fs";
import { createRequire } from "node:module";
import { homedir } from "node:os";
import { join } from "node:path";
import { recordValue } from "./normalizer.ts";
import { stringValue } from "./runtimeValues.ts";
import type { SidecarConfigOption } from "./sessionSettings.ts";

const prefix = "cc-switch/";
const providers = [
  {
    id: "deepseek",
    name: "DeepSeek",
    endpoint: "https://api.deepseek.com/anthropic"
  },
  { id: "ollama", name: "Ollama Cloud", endpoint: "https://ollama.com" }
];
const modelKeys = [
  "ANTHROPIC_MODEL",
  "ANTHROPIC_DEFAULT_OPUS_MODEL",
  "ANTHROPIC_DEFAULT_SONNET_MODEL",
  "ANTHROPIC_DEFAULT_HAIKU_MODEL",
  "ANTHROPIC_SMALL_FAST_MODEL",
  "CLAUDE_CODE_SUBAGENT_MODEL"
];
const authKeys = ["ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"];
type Env = Record<string, string | undefined>;
type Profile = {
  id: string;
  name: string;
  endpoint: string;
  models: string[];
  env: Env;
};

export function isCCSwitchModel(model: string): boolean {
  return model.startsWith(prefix);
}

function profileFromJSON(
  provider: (typeof providers)[number],
  raw: string
): Profile | undefined {
  try {
    const source = recordValue(recordValue(JSON.parse(raw))?.env);
    if (
      !source ||
      stringValue(source.ANTHROPIC_BASE_URL).replace(/\/$/u, "") !==
        provider.endpoint
    )
      return;
    const env: Env = { ANTHROPIC_BASE_URL: provider.endpoint };
    for (const key of authKeys) {
      const value = stringValue(source[key]);
      if (value) env[key] = value;
    }
    if (!authKeys.some((key) => env[key])) return;
    const models = new Set<string>();
    for (const key of modelKeys) {
      const model = stringValue(source[key]);
      if (!/^[a-z0-9][a-z0-9._:/-]*$/iu.test(model) || model.includes("::"))
        continue;
      models.add(model);
      env[key] = model;
    }
    if (models.size) return { ...provider, models: [...models], env };
  } catch {
    // Never include the settings JSON or parse error in diagnostics.
  }
}

function profiles(): Profile[] {
  const path = join(homedir(), ".cc-switch", "cc-switch.db");
  if (!existsSync(path)) return [];
  try {
    const { DatabaseSync } = createRequire(import.meta.url)(
      "node:sqlite"
    ) as typeof import("node:sqlite");
    const db = new DatabaseSync(path, { readOnly: true });
    try {
      const rows = db
        .prepare(
          "SELECT id, settings_config FROM providers WHERE app_type='claude' AND id IN ('deepseek','ollama')"
        )
        .all();
      return providers.flatMap((provider) => {
        const row = rows.find((row) => row.id === provider.id);
        const profile = profileFromJSON(
          provider,
          stringValue(row?.settings_config)
        );
        return profile ? [profile] : [];
      });
    } finally {
      db.close();
    }
  } catch {
    // Optional integration. An explicit route must still fail closed below.
    return [];
  }
}

function route(id: string, model: string): string {
  return prefix + id + "::" + model;
}

export function claudeModelRouting(selected: string, base: Env) {
  const catalog = profiles();
  const options: SidecarConfigOption["options"] = catalog.flatMap((profile) =>
    profile.models.map((model) => ({
      value: route(profile.id, model),
      name: model + " (" + profile.name + ")"
    }))
  );
  const current = catalog.find(
    (p) => p.endpoint === base.ANTHROPIC_BASE_URL?.replace(/\/$/u, "")
  );
  const defaultSource = current?.name;
  if (!isCCSwitchModel(selected))
    return { options, defaultSource, model: selected, env: base };
  for (const profile of catalog) {
    const model = profile.models.find(
      (id) => route(profile.id, id) === selected
    );
    if (!model) continue;
    // A Claude subprocess owns one endpoint. Never carry credentials, gateway
    // switches or role aliases across that boundary, including mixed-case Windows keys.
    const env: Env = {};
    for (const [key, value] of Object.entries(base)) {
      if (
        !/^(ANTHROPIC_|CLAUDE_CODE_(?:PROVIDER_MANAGED_BY_HOST|USE_(?:BEDROCK|VERTEX|FOUNDRY)|OAUTH_TOKEN|SUBAGENT_MODEL|API_KEY))/iu.test(
          key
        )
      )
        env[key] = value;
    }
    // The CLI reloads settings.json *after* spawn. Keep it from overriding
    // host-selected auth and routing while still loading user/project rules.
    Object.assign(env, profile.env, {
      ANTHROPIC_MODEL: model,
      CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST: "1"
    });
    return { options, defaultSource, model, env };
  }
  throw new Error(
    "Selected Claude model or CC Switch provider is unavailable. Check its configuration or select another model."
  );
}
