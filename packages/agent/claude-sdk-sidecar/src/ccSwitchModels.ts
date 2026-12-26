import { existsSync } from "node:fs";
import { createRequire } from "node:module";
import { homedir } from "node:os";
import { join } from "node:path";
import { recordValue } from "./normalizer.ts";
import { stringValue } from "./runtimeValues.ts";
import type { SidecarConfigOption } from "./sessionSettings.ts";

const prefix = "cc-switch/";
// Existing session IDs predate custom profiles. Keep their endpoint guarantees.
const legacyEndpoints = new Map([
  ["deepseek", "https://api.deepseek.com/anthropic"],
  ["ollama", "https://ollama.com"]
]);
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

function claudeEndpoint(raw: string): string | undefined {
  if (!URL.canParse(raw) || /[?#\\\s]/u.test(raw)) return;
  const url = new URL(raw);
  if (url.username || url.password) return;
  const local = ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname);
  if (url.protocol !== "https:" && !(local && url.protocol === "http:")) return;
  return url.href.replace(/\/$/u, "");
}

function profileFromRow(row: Record<string, unknown>): Profile | undefined {
  try {
    const id = stringValue(row.id);
    // The menu uses a final parenthesized supplier label for switch confirmation.
    const name = stringValue(row.name)
      .replaceAll("(", "（")
      .replaceAll(")", "）");
    if (!/^[a-z0-9._-]+$/iu.test(id) || !name || /[\u0000-\u001f]/u.test(name))
      return;
    const meta = stringValue(row.meta);
    const format =
      meta && stringValue(recordValue(JSON.parse(meta))?.apiFormat);
    if (format && format !== "anthropic") return;
    const source = recordValue(
      recordValue(JSON.parse(stringValue(row.settings_config)))?.env
    );
    if (!source) return;
    const endpoint = claudeEndpoint(stringValue(source.ANTHROPIC_BASE_URL));
    const pinned = legacyEndpoints.get(id);
    if (!endpoint || (pinned && endpoint !== pinned)) return;
    const env: Env = { ANTHROPIC_BASE_URL: endpoint };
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
    if (models.size) return { id, name, endpoint, models: [...models], env };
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
      const hasMeta = db
        .prepare(
          "SELECT 1 FROM pragma_table_info('providers') WHERE name='meta'"
        )
        .get();
      const rows = db
        .prepare(
          "SELECT id, name, settings_config" +
            (hasMeta ? ", meta" : "") +
            " FROM providers WHERE app_type='claude' ORDER BY id"
        )
        .all();
      const catalog = rows.flatMap((row) => profileFromRow(row) ?? []);
      // Distinct accounts must never share a confirmation label.
      const used = new Set<string>();
      for (const profile of catalog) {
        const name = profile.name;
        let index = 1;
        while (used.has(profile.name)) profile.name = name + " #" + ++index;
        used.add(profile.name);
      }
      return catalog;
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
  const endpoint = claudeEndpoint(stringValue(base.ANTHROPIC_BASE_URL));
  const matches = catalog.filter((p) => p.endpoint === endpoint);
  const accounts =
    matches.length > 1
      ? matches.filter((p) =>
          authKeys.some((key) => base[key] && base[key] === p.env[key])
        )
      : matches;
  const defaultSource = accounts.length === 1 ? accounts[0]?.name : undefined;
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
