// Phones and touch screens have no pane, so each section gets its finished
// terminal screen under the text, copied from the recorded frames and scaled to fit.
import { frameFor } from './beats';

export function initShots(reduced: boolean): void {
  if (!matchMedia('(max-width: 1023px), (pointer: coarse)').matches) return;
  for (const sec of document.querySelectorAll<HTMLElement>('section.sec')) {
    const src = document.querySelector<HTMLElement>(`#pane .fr[data-key="${frameFor(sec.dataset.file!, sec.dataset.beat!, 1, reduced)}"] .tui`);
    if (!src) continue;
    const box = document.createElement('div');
    box.className = 'sec-shot';
    box.setAttribute('aria-hidden', 'true');
    const tui = src.cloneNode(true) as HTMLElement;
    box.append(tui);
    sec.querySelector('.in')!.append(box);
    const fit = () => {
      const s = Math.min(1, box.clientWidth / tui.offsetWidth);
      tui.style.transform = `scale(${s})`;
      box.style.height = Math.ceil(tui.offsetHeight * s) + 'px';
    };
    new ResizeObserver(fit).observe(box);
    fit();
  }
}
