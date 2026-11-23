// A small client-side router over the History API. Pages are plain
// <a href> links; clicks on app paths are routed here instead of loading
// a new page.
import { isAppPath } from './paths.js';

const current = $state({ path: location.pathname, search: location.search });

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

export function navigate(to, { replace = false } = {}) {
  const u = new URL(to, location.href);
  const same = u.pathname === location.pathname && u.search === location.search;
  if (same && !replace) return;
  history[replace || same ? 'replaceState' : 'pushState']({}, '', u.pathname + u.search + u.hash);
  const newPage = u.pathname !== current.path;
  current.path = u.pathname;
  current.search = u.search;
  if (newPage && !replace) window.scrollTo(0, 0);
}

window.addEventListener('popstate', () => {
  current.path = location.pathname;
  current.search = location.search;
});

// interceptLinks routes plain left clicks on same-origin app links.
export function interceptLinks(e) {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = e.target.closest?.('a[href]');
  if (!a || a.target || a.hasAttribute('download')) return;
  const u = new URL(a.href, location.href);
  if (u.origin !== location.origin || !isAppPath(u.pathname)) return;
  e.preventDefault();
  navigate(u.pathname + u.search + u.hash);
}
