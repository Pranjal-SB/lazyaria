import { HOST_NAME } from "./names.js";

const MISSING = {
  ok: false,
  error: { code: "host_missing", text: "lazyaria is not connected to this browser. Run: laria browser status" },
};

// makeSender wraps runtime.sendNativeMessage. A host that cannot be started
// (not installed, wrong origin, exited without a reply) becomes host_missing.
export function makeSender(sendNativeMessage) {
  return async (msg) => {
    try {
      const reply = await sendNativeMessage(HOST_NAME, msg);
      return reply && typeof reply === "object" ? reply : MISSING;
    } catch {
      return MISSING;
    }
  };
}

export const sendHost = makeSender((name, msg) => (globalThis.browser ?? globalThis.chrome).runtime.sendNativeMessage(name, msg));

// One long-lived port for the popup: the host serves until stdin closes, so every status call
// shares it instead of starting a host process. Calls must not overlap (the poller guarantees it).
export function makePortClient(connectNative, timeoutMs = 40_000) {
  let port = null;
  let waiter = null;
  let timer = null;
  const settle = (v) => {
    clearTimeout(timer);
    const w = waiter;
    waiter = null;
    if (w) w(v);
  };
  const drop = () => {
    const p = port;
    port = null;
    try { p && p.disconnect(); } catch { /* already gone */ }
    settle(MISSING);
  };
  return {
    send(msg) {
      return new Promise((resolve) => {
        try {
          if (!port) {
            const p = connectNative(HOST_NAME);
            p.onMessage.addListener((m) => settle(m && typeof m === "object" ? m : MISSING));
            p.onDisconnect.addListener(() => { if (port === p) port = null; settle(MISSING); });
            port = p;
          }
          waiter = resolve;
          timer = setTimeout(drop, timeoutMs);
          port.postMessage(msg);
        } catch {
          drop();
          resolve(MISSING);
        }
      });
    },
    close() {
      const p = port;
      port = null;
      try { p && p.disconnect(); } catch { /* already gone */ }
    },
  };
}
