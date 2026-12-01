// A small client-side router over the History API. Pages are plain
// <a href> links; clicks on app paths are routed here instead of loading
// a new page. Each entry the app pushes is numbered (history.state.n), so
// the app's own Back buttons can go back in the browser's history when
// there is an app page behind, and each entry keeps where the page was
// scrolled, so going back (either Back) returns to the same place.
import { isAppPath } from './paths.js';

const current = $state({ path: location.pathname, search: location.search });

history.scrollRestoration = 'manual';
if (typeof history.state?.n !== 'number') history.replaceState({ ...history.state, n: 0 }, '');

export const router = {
  get path() {
    return current.path;
  },
  get search() {
    return current.search;
  },
  get query() {
    return new URLSearchParams(current.search);
  },
};

// keepScroll saves where the current entry is scrolled.
function keepScroll() {
  history.replaceState({ ...history.state, y: window.scrollY }, '');
}

export function navigate(to, { replace = false } = {}) {
  const u = new URL(to, location.href);
  const same = u.pathname === location.pathname && u.search === location.search;
  if (same && !replace) return;
  const n = history.state?.n ?? 0;
  const url = u.pathname + u.search + u.hash;
  if (replace || same) {
    history.replaceState({ n }, '', url);
  } else {
    keepScroll();
    history.pushState({ n: n + 1 }, '', url);
  }
  const newPage = u.pathname !== current.path;
  current.path = u.pathname;
  current.search = u.search;
  if (newPage && !replace) window.scrollTo(0, 0);
}

// back goes back in the browser's history when the app pushed the page
// before this one; else (a page opened from a link or a bookmark) it
// replaces this page with fallback, so Back still leads somewhere.
export function back(fallback) {
  if ((history.state?.n ?? 0) > 0) history.back();
  else navigate(fallback, { replace: true });
}

// backLink is an <a onclick> for an app Back link: a plain click goes
// back (see back); a middle or modified click opens its href as usual.
export function backLink(e) {
  if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  back(e.currentTarget.getAttribute('href'));
}

// restoreScroll scrolls back to y once the page is tall enough: pages
// load their data after they are drawn, so it tries for a moment.
let restoring = 0;
function restoreScroll(y) {
  const run = ++restoring;
  const until = performance.now() + 2000;
  const step = () => {
    if (run !== restoring) return;
    const max = document.documentElement.scrollHeight - window.innerHeight;
    window.scrollTo(0, Math.min(y, Math.max(0, max)));
    if (max < y && performance.now() < until) requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}
// A scroll by the person stops a restore in progress.
for (const ev of ['wheel', 'touchstart', 'keydown']) window.addEventListener(ev, () => restoring++, { passive: true });

window.addEventListener('popstate', () => {
  current.path = location.pathname;
  current.search = location.search;
  restoreScroll(history.state?.y ?? 0);
});

// interceptLinks routes plain left clicks on same-origin app links.
export function interceptLinks(e) {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = e.target.closest?.('a[href]');
  if (!a || a.target || a.hasAttribute('download')) return;
  const u = new URL(a.href, location.href);
  if (u.origin !== location.origin || !isAppPath(u.pathname)) return;
  e.preventDefault();
  navigate(u.pathname + u.search + u.hash, { replace: a.hasAttribute('data-replace') });
}
