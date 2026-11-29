import { HOST_NAME } from "./names.js";

const MISSING = {
  ok: false,
  error: { code: "host_missing", text: "lazyaria is not connected to this browser. Run `laria doctor`." },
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
