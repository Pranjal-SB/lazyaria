// Key bar: a copy install, space pause the art, r replay the hero, q top, ? keys.
// Ignored while anything that takes text has focus.
export const INSTALL = 'curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh';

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
  try { navigator.clipboard.writeText(INSTALL).then(() => toast('Copied the install command'), select); } catch { select(); }
}

const typing = (a: Element | null) => !!a && ((a as HTMLElement).isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName));

export function initKeys(act: KeyActions): void {
  const keys = document.getElementById('keys')!;
  const box = keys.querySelector<HTMLElement>('.keys-in')!;
  let back: Element | null = null;
  const show = (on: boolean) => {
    keys.classList.toggle('on', on);
    if (on) { back = document.activeElement; box.focus(); } else (back as HTMLElement | null)?.focus?.();
  };
  keys.addEventListener('click', (e) => { if (e.target === keys) show(false); });
  const top = () => scrollTo({ top: 0, behavior: act.reduced ? 'auto' : 'smooth' });
  const run = (k: string) => {
    if (k === '?') show(!keys.classList.contains('on'));
    else if (k === 'a') copyInstall();
    else if (k === ' ') toast(act.pause() ? 'Paused. Press space to resume.' : 'Resumed');
    else if (k === 'r') { top(); act.replay(); toast('Downloading the hero again'); }
    else if (k === 'q') top();
  };
  document.querySelectorAll<HTMLElement>('.keybar [data-k]').forEach((b) => b.addEventListener('click', () => run(b.dataset.k!)));
  document.querySelectorAll('[data-copy]').forEach((b) => b.addEventListener('click', () => copyInstall(b)));
  addEventListener('keydown', (e) => {
    if (e.metaKey || e.ctrlKey || e.altKey || typing(document.activeElement)) return;
    if (keys.classList.contains('on')) { if (e.key === 'Escape' || e.key === '?') { e.preventDefault(); show(false); } return; }
    if (e.key === ' ' && /^(BUTTON|A)$/.test(document.activeElement?.tagName ?? '')) return;
    if (['?', 'a', ' ', 'r', 'q'].includes(e.key)) { e.preventDefault(); run(e.key); }
  });
}
