// Key bar: a copy install, space pause the art, r replay the hero, q top, ? keys.
// Ignored while anything that takes text has focus.
export interface KeyActions { pause(): boolean; replay(): void; reduced: boolean }

let toastTimer = 0;
export function toast(msg: string): void {
  const el = document.getElementById('toast')!;
  el.textContent = msg;
  el.classList.add('on');
  clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => el.classList.remove('on'), 3200);
}

export function copyInstall(from?: Element | null): void {
  const select = () => {
    const code = (from?.closest('.install') ?? document).querySelector('.install code')!;
    const r = document.createRange();
    r.selectNodeContents(code);
    const s = getSelection()!;
    s.removeAllRanges();
    s.addRange(r);
    toast('Selected. Press ctrl+c to copy.');
  };
  const btn = from?.closest<HTMLElement>('[data-copy]');
  const install = (btn ?? document.querySelector<HTMLElement>('[data-copy]')!).dataset.copy!; // the command is written once, in site.mjs
  const done = () => {
    toast('Copied the install command');
    if (!btn) return;
    btn.classList.add('done');
    btn.setAttribute('aria-label', 'Copied');
    window.setTimeout(() => { btn.classList.remove('done'); btn.setAttribute('aria-label', 'Copy install command'); }, 1600);
  };
  try { navigator.clipboard.writeText(install).then(done, select); } catch { select(); }
}

const typing = (a: Element | null) => !!a && ((a as HTMLElement).isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName));

export function initKeys(act: KeyActions): void {
  const keys = document.getElementById('keys') as HTMLDialogElement;
  // A native modal dialog traps focus, closes on Esc and returns focus.
  const show = (on: boolean) => { if (on && !keys.open) keys.showModal(); else if (!on && keys.open) keys.close(); };
  keys.addEventListener('click', (e) => { if (e.target === keys || (e.target as Element).closest('[data-close]')) keys.close(); });
  const top = () => scrollTo({ top: 0, behavior: act.reduced ? 'auto' : 'smooth' });
  const run = (k: string) => {
    if (k === '?') show(!keys.open);
    else if (k === 'a') copyInstall();
    else if (k === ' ') toast(act.pause() ? 'Paused. Press space to resume.' : 'Resumed');
    else if (k === 'r') { top(); act.replay(); toast('Downloading the hero again'); }
    else if (k === 'q') top();
  };
  document.querySelectorAll<HTMLElement>('.keybar [data-k]').forEach((b) => b.addEventListener('click', () => run(b.dataset.k!)));
  document.querySelectorAll('[data-copy]').forEach((b) => b.addEventListener('click', () => copyInstall(b)));
  addEventListener('keydown', (e) => {
    if (e.metaKey || e.ctrlKey || e.altKey || typing(document.activeElement)) return;
    if (keys.open) { if (e.key === '?') { e.preventDefault(); show(false); } return; }
    if (e.key === ' ' && /^(BUTTON|A)$/.test(document.activeElement?.tagName ?? '')) return;
    if (['?', 'a', ' ', 'r', 'q'].includes(e.key)) { e.preventDefault(); run(e.key); }
  });
}
