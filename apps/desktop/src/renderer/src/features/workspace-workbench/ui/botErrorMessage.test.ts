import assert from "node:assert/strict";
import { test } from "node:test";
import { botErrorMessageKey } from "./botErrorMessage.ts";

test("Bot actions localize recognized business reasons without rendering diagnostics", () => {
  assert.equal(
    botErrorMessageKey({
      error: {
        code: "invalid_request",
        reason: "bot_source_full_access_required",
        developerMessage: "filesystem path supplied to the daemon"
      }
    }),
    "bots.errors.sourceFullAccessRequired"
  );
  assert.equal(
    botErrorMessageKey({
      error: {
        code: "invalid_request",
        reason: "internal_secret",
        developerMessage: "internal secret"
      }
    }),
    "bots.error"
  );
  assert.equal(botErrorMessageKey(Error("raw transport state")), "bots.error");
});
