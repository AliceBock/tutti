import { readFileSync, statSync } from "node:fs";
import { isAbsolute, normalize } from "node:path";
import type {
  Options as ClaudeQueryOptions,
  SdkPluginConfig
} from "@anthropic-ai/claude-agent-sdk";

const claudeSystemPromptFileEnv = "TUTTI_CLAUDE_SYSTEM_PROMPT_FILE";
const claudePluginDirEnv = "TUTTI_CLAUDE_PLUGIN_DIR";
const claudeAdditionalDirectoriesEnv =
  "TUTTI_CLAUDE_ADDITIONAL_DIRECTORIES_JSON";

export type ClaudeToolsOption = NonNullable<ClaudeQueryOptions["tools"]>;

// Keep platform startup, proxy/TLS, and explicit model credentials. Do not
// inherit SDK routing, personal settings, or subprocess preload overrides.
const claudeBotEnvKeys = new Set([
  "PATH",
  "SYSTEMROOT",
  "WINDIR",
  "COMSPEC",
  "PATHEXT",
  "HOME",
  "USERPROFILE",
  "LOCALAPPDATA",
  "APPDATA",
  "TMP",
  "TEMP",
  "TMPDIR",
  "LANG",
  "LC_ALL",
  "HTTP_PROXY",
  "HTTPS_PROXY",
  "ALL_PROXY",
  "NO_PROXY",
  "SSL_CERT_FILE",
  "SSL_CERT_DIR",
  "NODE_EXTRA_CA_CERTS",
  "CLAUDE_CONFIG_DIR",
  "CLAUDE_CODE_EXECUTABLE",
  "CLAUDE_CODE_GIT_BASH_PATH",
  "TUTTI_CLAUDE_CODE_FALLBACK_EXECUTABLE",
  "ANTHROPIC_API_KEY",
  "ANTHROPIC_AUTH_TOKEN",
  "ANTHROPIC_BASE_URL"
]);

export function claudeBotQueryEnv(env: NodeJS.ProcessEnv): NodeJS.ProcessEnv {
  const isolated: NodeJS.ProcessEnv = {};
  for (const [key, value] of Object.entries(env)) {
    const name = process.platform === "win32" ? key.toUpperCase() : key;
    if (
      claudeBotEnvKeys.has(name) ||
      ["http_proxy", "https_proxy", "all_proxy", "no_proxy"].includes(name)
    ) {
      isolated[name] = value;
    }
  }
  if (!isolated.ANTHROPIC_API_KEY && !isolated.ANTHROPIC_AUTH_TOKEN) {
    throw new Error(
      "Configure an Anthropic-compatible Model Plan for this Claude Code Bot or supply an Anthropic API credential to Tutti"
    );
  }
  return {
    ...isolated,
    CLAUDE_CODE_DISABLE_AUTO_MEMORY: "1",
    ENABLE_CLAUDEAI_MCP_SERVERS: "false",
    CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: "1",
    DISABLE_AUTOUPDATER: "1"
  };
}

export type SidecarClaudeOptions = {
  fixedReadOnly?: boolean;
  fixedFullAccess?: boolean;
  systemPromptAppend: string;
  planModeInstructions: string;
  allowedTools: string[];
  disallowedTools: string[];
  additionalDirectories: string[];
  plugins: SdkPluginConfig[];
  extraArgs: Record<string, string | null>;
  tools: ClaudeToolsOption;
  mcpServers: NonNullable<ClaudeQueryOptions["mcpServers"]>;
};

export function sidecarClaudeOptionsFromPayload(
  payload: Record<string, unknown>
): SidecarClaudeOptions {
  const env = stringRecordValue(payload.env);
  const fixedReadOnly = payload.fixedReadOnly === true;
  const fixedFullAccess = payload.fixedFullAccess === true;
  if (fixedReadOnly || fixedFullAccess) {
    if (!env.CLAUDE_CONFIG_DIR || !isAbsolute(env.CLAUDE_CONFIG_DIR)) {
      throw new Error(
        "Claude Code Bot requires a private configuration directory"
      );
    }
    return {
      ...(fixedReadOnly ? { fixedReadOnly: true } : { fixedFullAccess: true }),
      systemPromptAppend: claudeSystemPromptAppend(
        env[claudeSystemPromptFileEnv]
      ),
      planModeInstructions: "",
      allowedTools: [],
      disallowedTools: fixedReadOnly ? ["*"] : [],
      additionalDirectories: [],
      plugins: [],
      extraArgs: { bare: null, "disable-slash-commands": null },
      tools: fixedReadOnly
        ? []
        : ["Read", "Glob", "Grep", "Bash", "Edit", "Write", "NotebookEdit"],
      mcpServers: {}
    };
  }
  const explicitSystemPrompt = stringValue(payload.systemPromptAppend);
  const explicitPlugins = pluginListValue(payload.plugins);
  const extraArgs = stringRecordValue(payload.extraArgs);
  const pluginDir = explicitPlugins.length > 0 ? "" : env[claudePluginDirEnv];
  const additionalDirectories = claudeAdditionalDirectories(
    env[claudeAdditionalDirectoriesEnv]
  );

  if (pluginDir) {
    let info;
    try {
      info = statSync(pluginDir);
    } catch (error) {
      throw new Error(`stat claude plugin dir: ${errorMessage(error)}`);
    }
    if (!info.isDirectory()) {
      throw new Error(`claude plugin dir is not a directory: ${pluginDir}`);
    }
    if (!("plugin-dir" in extraArgs)) {
      extraArgs["plugin-dir"] = pluginDir;
    }
  }

  return {
    systemPromptAppend:
      explicitSystemPrompt ||
      claudeSystemPromptAppend(env[claudeSystemPromptFileEnv]),
    planModeInstructions: stringValue(payload.planModeInstructions),
    allowedTools: stringArrayValue(payload.allowedTools),
    disallowedTools: stringArrayValue(payload.disallowedTools),
    additionalDirectories,
    plugins:
      explicitPlugins.length > 0
        ? explicitPlugins
        : pluginDir
          ? [{ type: "local", path: pluginDir }]
          : [],
    extraArgs,
    tools: toolsValue(payload.tools) ?? {
      type: "preset",
      preset: "claude_code"
    },
    mcpServers: mcpServersValue(payload.mcpServers)
  };
}

function claudeSystemPromptAppend(path: string | null | undefined): string {
  if (!path) {
    return "";
  }
  try {
    return readFileSync(path, "utf8").trim();
  } catch (error) {
    throw new Error(`read claude system prompt: ${errorMessage(error)}`);
  }
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function claudeQueryOptionOverrides(
  options: SidecarClaudeOptions
): Pick<
  ClaudeQueryOptions,
  | "systemPrompt"
  | "tools"
  | "allowedTools"
  | "planModeInstructions"
  | "disallowedTools"
  | "additionalDirectories"
  | "plugins"
  | "extraArgs"
  | "mcpServers"
  | "settingSources"
  | "strictMcpConfig"
> {
  return {
    systemPrompt: {
      type: "preset",
      preset: "claude_code",
      ...(options.systemPromptAppend
        ? { append: options.systemPromptAppend }
        : {})
    },
    tools: options.tools,
    ...(options.fixedReadOnly || options.fixedFullAccess
      ? { settingSources: [], strictMcpConfig: true, mcpServers: {} }
      : {}),
    ...(options.allowedTools.length > 0
      ? { allowedTools: options.allowedTools }
      : {}),
    ...(options.planModeInstructions
      ? { planModeInstructions: options.planModeInstructions }
      : {}),
    ...(options.disallowedTools.length > 0
      ? { disallowedTools: options.disallowedTools }
      : {}),
    ...(options.additionalDirectories.length > 0
      ? { additionalDirectories: options.additionalDirectories }
      : {}),
    ...(options.plugins.length > 0 ? { plugins: options.plugins } : {}),
    ...(Object.keys(options.extraArgs).length > 0
      ? { extraArgs: options.extraArgs }
      : {}),
    ...(Object.keys(options.mcpServers).length > 0
      ? { mcpServers: options.mcpServers }
      : {})
  };
}

function claudeAdditionalDirectories(
  encoded: string | null | undefined
): string[] {
  if (!encoded) {
    return [];
  }
  let decoded: unknown;
  try {
    decoded = JSON.parse(encoded);
  } catch (error) {
    throw new Error(
      `decode claude additional directories: ${errorMessage(error)}`
    );
  }
  if (!Array.isArray(decoded) || decoded.length === 0 || decoded.length > 32) {
    throw new Error(
      "claude additional directories must be a non-empty array with at most 32 entries"
    );
  }
  const directories: string[] = [];
  const seen = new Set<string>();
  for (const item of decoded) {
    const directory = normalize(stringValue(item));
    if (!directory || !isAbsolute(directory)) {
      throw new Error("claude additional directory must be absolute");
    }
    if (seen.has(directory)) {
      continue;
    }
    let info;
    try {
      info = statSync(directory);
    } catch (error) {
      throw new Error(
        `stat claude additional directory: ${errorMessage(error)}`
      );
    }
    if (!info.isDirectory()) {
      throw new Error(
        `claude additional directory is not a directory: ${directory}`
      );
    }
    seen.add(directory);
    directories.push(directory);
  }
  return directories;
}

function mcpServersValue(
  value: unknown
): NonNullable<ClaudeQueryOptions["mcpServers"]> {
  const record = recordValue(value);
  if (!record) {
    return {};
  }
  return record as NonNullable<ClaudeQueryOptions["mcpServers"]>;
}

function stringValue(value: unknown): string {
  return typeof value === "string" ? value.trim() : "";
}

function recordValue(value: unknown): Record<string, unknown> | undefined {
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    return undefined;
  }
  return value as Record<string, unknown>;
}

function stringArrayValue(value: unknown): string[] {
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map(stringValue).filter((item) => item !== "");
}

function stringRecordValue(value: unknown): Record<string, string | null> {
  const record = recordValue(value);
  if (!record) {
    return {};
  }
  const out: Record<string, string | null> = {};
  for (const [key, item] of Object.entries(record)) {
    const name = stringValue(key);
    if (!name) {
      continue;
    }
    if (item === null) {
      out[name] = null;
      continue;
    }
    const text = stringValue(item);
    if (text) {
      out[name] = text;
    }
  }
  return out;
}

function pluginListValue(value: unknown): SdkPluginConfig[] {
  if (!Array.isArray(value)) {
    return [];
  }
  const plugins: SdkPluginConfig[] = [];
  for (const item of value) {
    const record = recordValue(item);
    if (!record || record.type !== "local") {
      continue;
    }
    const path = stringValue(record.path);
    if (!path) {
      continue;
    }
    plugins.push({
      type: "local",
      path,
      ...(record.skipMcpDiscovery === true ? { skipMcpDiscovery: true } : {})
    });
  }
  return plugins;
}

function toolsValue(value: unknown): ClaudeToolsOption | undefined {
  if (Array.isArray(value)) {
    return stringArrayValue(value);
  }
  const record = recordValue(value);
  if (record && record.type === "preset" && record.preset === "claude_code") {
    return { type: "preset", preset: "claude_code" };
  }
  return undefined;
}
