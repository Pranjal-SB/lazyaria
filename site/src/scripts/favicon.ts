// The tab icon is the monogram; its "a" fills in as the visitor scrolls down.
// Reduced motion keeps the static icon.
import { pageProgress } from './progress';
import { pieces, monogramSVG } from '../lib/monogram.mjs';

// 32 is the small-tab look (solid cells, no patterns); 64 and up switches to the legend patterns.
const SIZE = 32;

export function initFavicon(reduced: boolean): void {
  if (reduced) return;
  const link = document.getElementById('favicon') as HTMLLinkElement | null;
  if (!link) return;
  // Only the live icon may stay: a browser could otherwise pick a static PNG for the tab.
  document.querySelectorAll('link[rel~="icon"]').forEach((l) => { if (l !== link) l.remove(); });
  let last = '', queued = false;
  const draw = () => {
    const p = pageProgress(), { done, now } = pieces(SIZE, p), key = done + '/' + now;
    if (key === last) return;
    last = key;
    link.href = 'data:image/svg+xml,' + encodeURIComponent(monogramSVG(SIZE, p));
  };
  draw();
  addEventListener('scroll', () => {
    if (queued) return;
    queued = true;
    requestAnimationFrame(() => { queued = false; draw(); });
  }, { passive: true });
  addEventListener('resize', draw);
  // The anchor jump or scroll restore can land after init.
  addEventListener('load', draw);
  addEventListener('pageshow', draw);
}
