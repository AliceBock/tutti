import { execFile } from "node:child_process";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

const require = createRequire(import.meta.url);

test("desktop renderer component workflows", async (t) => {
  const vitest = join(
    dirname(require.resolve("vitest/package.json")),
    "vitest.mjs"
  );
  const cwd = fileURLToPath(new URL("../", import.meta.url));
  try {
    const { stdout } = await promisify(execFile)(
      process.execPath,
      [
        vitest,
        "run",
        "src/renderer/src/features/workspace-workbench/ui/WorkspaceBotPanel.spec.tsx"
      ],
      { cwd }
    );
    t.diagnostic(stdout.trim());
  } catch (error) {
    throw new Error(
      [error.message, error.stdout, error.stderr].filter(Boolean).join("\n"),
      { cause: error }
    );
  }
});
