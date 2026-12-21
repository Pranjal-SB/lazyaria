// A new-issue link on the project's tracker with the facts a report needs already filled in.
export function issueUrl(issuesUrl, { browser, userAgent, extension, lazyaria }) {
  const body = [
    "Browser and version: " + userAgent,
    "Extension " + extension,
    "lazyaria: " + (lazyaria || "not connected"),
    "",
    "What I tried:",
    "",
  ].join("\n");
  const q = new URLSearchParams({ title: "Support for " + browser, body });
  return issuesUrl + "/new?" + q;
}
