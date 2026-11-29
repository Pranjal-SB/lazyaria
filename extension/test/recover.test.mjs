import test from "node:test";
import assert from "node:assert/strict";
import { resumeStranded } from "../src/recover.js";

const paused = [
  { id: 1, url: "https://h/a", finalUrl: "https://h/a" },
  { id: 2, url: "https://h/b", finalUrl: "https://cdn/b" },
  { id: 3, url: "https://h/other" },
];
test("resumes paused items whose url was in flight, by final url or url", async () => {
  const resumed = [];
  const q = [];
  await resumeStranded({
    saved: { "https://h/a": 1, "https://cdn/b": 1 },
    search: async (x) => (q.push(x), paused),
    resume: async (id) => { resumed.push(id); },
  });
  assert.deepEqual(q, [{ state: "in_progress", paused: true }]);
  assert.deepEqual(resumed, [1, 2]);
});
test("nothing saved means no search", async () => {
  let called = false;
  await resumeStranded({ saved: {}, search: async () => { called = true; return []; }, resume: async () => {} });
  assert.equal(called, false);
});
test("a failing resume does not stop the others", async () => {
  const resumed = [];
  await resumeStranded({
    saved: { "https://h/a": 1, "https://cdn/b": 1 },
    search: async () => paused,
    resume: async (id) => { resumed.push(id); if (id === 1) throw new Error("x"); },
  });
  assert.deepEqual(resumed, [1, 2]);
});
