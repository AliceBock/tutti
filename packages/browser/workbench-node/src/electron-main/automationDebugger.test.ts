import assert from "node:assert/strict";
import test from "node:test";
import vm from "node:vm";
import { BrowserNodeAutomationDriver } from "./automationDebugger.ts";
import type { BrowserGuestDebugger, BrowserGuestWebContents } from "./types.ts";

test("fill writes only to the snapshot field and rejects erased or stale values", async () => {
  class TextInput extends EventTarget {
    type = "text";
    isConnected = true;
    readOnly = false;
    disabled = false;
    #value = "previous";
    get value() {
      return this.#value;
    }
    set value(value: string) {
      this.#value = value;
    }
    closest() {
      return null;
    }
    matches() {
      return this.disabled;
    }
    focus() {}
  }
  const field = new TextInput();
  let draft = "keep the chat draft";
  let eraseValue = false;
  let formValue = field.value;
  field.addEventListener("input", () => {
    if (eraseValue) field.value = "";
    formValue = field.value;
  });
  const context = vm.createContext({
    HTMLInputElement: TextInput,
    Event,
    InputEvent: Event,
    field,
    setTimeout
  });
  const debuggerClient: BrowserGuestDebugger = {
    attach() {},
    detach() {},
    isAttached: () => true,
    async sendCommand(method, params) {
      switch (method) {
        case "Accessibility.enable":
        case "Runtime.releaseObject":
          return {};
        case "Accessibility.getFullAXTree":
          return {
            nodes: [
              { nodeId: "1", role: { value: "textbox" }, backendDOMNodeId: 7 }
            ]
          };
        case "DOM.resolveNode":
          assert.equal(params?.backendNodeId, 7);
          return { object: { objectId: "field" } };
        case "Runtime.callFunctionOn": {
          assert.equal(params?.objectId, "field");
          const args = (params?.arguments ?? []) as Array<{ value: unknown }>;
          context.args = args.map((argument) => argument.value);
          const value = await vm.runInContext(
            `(${String(params?.functionDeclaration)}).apply(field, args)`,
            context
          );
          return { result: { value } };
        }
        case "Input.insertText":
          draft += String(params?.text ?? "");
          return {};
        default:
          throw new Error(`Unexpected CDP command ${method}`);
      }
    }
  };
  const contents = {
    debugger: debuggerClient,
    isDestroyed: () => false,
    on() {},
    off() {}
  } as unknown as BrowserGuestWebContents;
  const driver = new BrowserNodeAutomationDriver(contents);
  const uid = (await driver.snapshot()).text.match(/uid=([\d_]+)/)?.[1];
  assert.ok(uid);
  assert.equal((await driver.fill(uid, "待校验")).text, `Filled ${uid}`);
  assert.equal(field.value, "待校验");
  assert.equal(formValue, "待校验");
  assert.equal(draft, "keep the chat draft");

  eraseValue = true;
  await assert.rejects(driver.fill(uid, "reverted"), /did not retain/);
  assert.equal(draft, "keep the chat draft");
  driver.invalidate();
  await assert.rejects(driver.fill(uid, "stale"), /snapshot|unknown|stale/i);
  driver.dispose();
});

test("automation request guard intercepts redirects and subresources", async () => {
  const commands: Array<{ method: string; params?: Record<string, unknown> }> =
    [];
  let attached = false;
  let messageListener:
    | ((event: unknown, method: string, params: unknown) => void)
    | null = null;
  const debuggerClient: BrowserGuestDebugger = {
    attach() {
      attached = true;
    },
    detach() {
      attached = false;
    },
    isAttached: () => attached,
    off(_event, listener) {
      if (messageListener === listener) messageListener = null;
      return this;
    },
    on(_event, listener) {
      messageListener = listener;
      return this;
    },
    async sendCommand(method, params) {
      commands.push({ method, ...(params ? { params } : {}) });
      return {};
    }
  };
  const contents = {
    debugger: debuggerClient,
    isDestroyed: () => false,
    off() {
      return this;
    },
    on() {
      return this;
    }
  } as unknown as BrowserGuestWebContents;
  const driver = new BrowserNodeAutomationDriver(contents);
  await driver.enableRequestGuard(async (url) =>
    url.startsWith("https://public.example/")
      ? { allowed: true }
      : {
          allowed: false,
          code: "blocked_by_policy",
          message: "blocked"
        }
  );

  const emitMessage = messageListener as
    | ((event: unknown, method: string, params: unknown) => void)
    | null;
  assert.ok(emitMessage);
  emitMessage(null, "Fetch.requestPaused", {
    request: { url: "https://public.example/script.js" },
    requestId: "public"
  });
  emitMessage(null, "Fetch.requestPaused", {
    request: { url: "http://169.254.169.254/latest/meta-data" },
    requestId: "private"
  });
  await new Promise((resolve) => setImmediate(resolve));

  assert.ok(
    commands.some(
      ({ method, params }) =>
        method === "Fetch.continueRequest" && params?.requestId === "public"
    )
  );
  assert.ok(
    commands.some(
      ({ method, params }) =>
        method === "Fetch.failRequest" && params?.requestId === "private"
    )
  );
  driver.dispose();
});

test("automation driver disposal does not access a destroyed WebContents debugger", async () => {
  let destroyed = false;
  let messageListener:
    | ((event: unknown, method: string, params: unknown) => void)
    | null = null;
  const debuggerClient: BrowserGuestDebugger = {
    attach() {},
    detach() {},
    isAttached: () => true,
    off(_event, listener) {
      if (messageListener === listener) messageListener = null;
      return this;
    },
    on(_event, listener) {
      messageListener = listener;
      return this;
    },
    async sendCommand() {
      return {};
    }
  };
  const contents = {
    get debugger() {
      if (destroyed) throw new TypeError("Object has been destroyed");
      return debuggerClient;
    },
    isDestroyed: () => destroyed,
    off() {
      return this;
    },
    on() {
      return this;
    }
  } as unknown as BrowserGuestWebContents;
  const driver = new BrowserNodeAutomationDriver(contents);
  await driver.enableRequestGuard(async () => ({ allowed: true }));
  const emitMessage = messageListener as
    | ((event: unknown, method: string, params: unknown) => void)
    | null;

  destroyed = true;
  emitMessage?.(null, "Fetch.requestPaused", {
    request: { url: "https://public.example/late.js" },
    requestId: "late"
  });
  await new Promise((resolve) => setImmediate(resolve));
  await assert.doesNotReject(driver.disableRequestGuard());
  assert.doesNotThrow(() => driver.dispose());
  assert.doesNotThrow(() => driver.dispose());
});
