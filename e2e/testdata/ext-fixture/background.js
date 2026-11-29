// Says hello to the native host once on install and keeps the reply, so a
// test can see that the browser started the host through the wrapper.
const HOST = "in.psbhatnagar.lazyaria";
chrome.runtime.onInstalled.addListener(async () => {
  const reply = await chrome.runtime.sendNativeMessage(HOST, { type: "hello", protocol: 1, version: "0.0.1" });
  await chrome.storage.local.set({ hello: JSON.stringify(reply) });
});
