// A new-issue link on the project's tracker with the facts a report needs already filled in.
export function issueUrl(issuesUrl, { browser, userAgent, extension, lazyaria }) {
  const body = [
    "Browser: " + browser,
    "User agent: " + userAgent,
    "Extension: " + extension,
    "lazyaria: " + (lazyaria || "not connected"),
    "",
    "What happened:",
  ].join("\n");
  const q = new URLSearchParams({ title: "Browser support: " + browser, body });
  return issuesUrl + "/new?" + q;
}
