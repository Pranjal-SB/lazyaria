// How far down the page the visitor is, from 0 (top) to 1 (bottom).
export function pageProgress(): number {
  const d = document.documentElement;
  return Math.min(1, Math.max(0, d.scrollTop / Math.max(1, d.scrollHeight - innerHeight)));
}
