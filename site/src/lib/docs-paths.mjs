// Maps a file under docs/ to its place on the site.

// "guides/index.md" -> "guides", "README.md" -> "" (the docs home).
export function route(file) {
  const p = file.replace(/\.md$/, '');
  if (p === 'README' || p === 'index') return '';
  return p.replace(/\/(index|README)$/, '');
}

// Collection id: docs are served under /docs/.
export function docId(file) {
  const r = route(file);
  return r ? `docs/${r}` : 'docs';
}

export function docUrl(file) {
  const r = route(file);
  return r ? `/docs/${r}/` : '/docs/';
}
