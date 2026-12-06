// The browser tab's title: "<page> · openkino", kept in step with the
// page on every move. Each route has a name of its own (routeName); a page
// whose name it loads (a title, a person, a shelf…) names itself with
// nameThisPage, which holds only while the address stays the same, so
// moving on never keeps the last page's name.
import { router } from './router.svelte.js';
import { t } from './i18n.js';

const named = $state({ path: '', name: '' });

// nameThisPage names the current page in the tab.
export function nameThisPage(name) {
  named.path = router.path;
  named.name = name ?? '';
}

// routeName is a path's own name, before (or without) what its page loads;
// '' for a page known only by what it loads.
export function routeName(path) {
  const fixed = {
    '/': 'nav.home',
    '/browse': 'nav.browse',
    '/search': 'search.label',
    '/history': 'nav.history',
    '/later': 'nav.later',
    '/queue': 'queues.title',
    '/admin': 'admin.title',
    '/people': 'people.title',
    '/series': 'nav.series',
    '/journeys': 'journeys.title',
    '/shelves': 'shelves.title',
    '/profiles': 'profiles.who',
  }[path];
  if (fixed) return t(fixed);
  if (path.startsWith('/journeys/')) return t('journeys.title');
  return '';
}

// tabTitle is the tab's title for path.
export function tabTitle(path) {
  const name = (named.path === path && named.name) || routeName(path);
  return name ? `${name} · openkino` : 'openkino';
}
