// Routes and links. Pure functions, tested with `node --test`.

// match returns the params of path against a pattern like "/title/:id",
// or null when it does not match. Params are decoded.
export function match(pattern, path) {
  const want = pattern.split('/').filter(Boolean);
  const got = path.split('/').filter(Boolean);
  if (want.length !== got.length) return null;
  const params = {};
  for (let i = 0; i < want.length; i++) {
    if (want[i].startsWith(':')) {
      try {
        params[want[i].slice(1)] = decodeURIComponent(got[i]);
      } catch {
        return null;
      }
    } else if (want[i] !== got[i]) {
      return null;
    }
  }
  return params;
}

const seg = encodeURIComponent;

// query builds "?a=1&b=2" from an object, leaving out empty values.
export function query(params) {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '' && v !== false) q.set(k, String(v));
  }
  const s = q.toString();
  return s ? '?' + s : '';
}

export const links = {
  home: () => '/',
  profiles: () => '/profiles',
  title: (id) => '/title/' + seg(id),
  season: (id, n) => '/title/' + seg(id) + '?season=' + n,
  // page is where a poster leads: the title's page, at the season of an
  // episode (videoId "tt0903747-s01e04"). Posters never start playing.
  page: (id, videoId) => {
    const m = /-s(\d+)e\d+$/.exec(videoId || '');
    return m ? links.season(id, Number(m[1])) : links.title(id);
  },
  person: (id) => '/person/' + seg(id),
  company: (id) => '/company/' + seg(id),
  browse: (params = {}) => '/browse' + query(params),
  // series: the Series page; status filters it, sort orders it.
  series: (status, sort) => '/series' + query({ status, sort }),
  // people is the people browser; role is actor (the default), director,
  // writer or producer.
  people: (role) => '/people' + query({ role: role === 'actor' ? '' : role }),
  search: (q) => '/search' + query({ q }),
  history: () => '/history',
  later: () => '/later',
  // journeys: the kinds; a kind (with a group for eras); one journey.
  journeys: (kind, group) => '/journeys' + (kind ? '/' + seg(kind) + (group ? '/' + seg(group) : '') : ''),
  journey: (id) => '/journey/' + seg(id),
  // shelves: the Shelves page; tab is a kind, "complete" or "missing" (the
  // shopping list). shelf: one shelf.
  shelves: (tab) => '/shelves' + query({ tab }),
  shelf: (id) => '/shelf/' + seg(id),
  // play is where a journey's title plays: a movie in the player, a
  // series on its page (which offers its next episode).
  play: (title) => (title.kind === 'series' ? links.title(title.id) : links.watch(title.id)),
  queue: (show) => (show ? '/queue?show=' + show : '/queue'),
  admin: () => '/admin',
  watch: (videoId, from) => '/watch/' + seg(videoId) + query({ t: from }),
};

// An app link is a same-origin path the client routes; media, pictures and
// the API are plain downloads.
export function isAppPath(path) {
  return !/^\/(api|media|img|assets)(\/|$)/.test(path);
}

// above is the page above path, where an app Back goes when no app page
// is behind it: a journey's kind, the list of shelves, else home.
export function above(path) {
  const p = path.split('/').filter(Boolean);
  if (p[0] === 'journeys' && p.length > 1) return '/journeys' + (p.length > 2 ? '/' + p[1] : '');
  if (p[0] === 'journey') return '/journeys';
  if (p[0] === 'shelf') return '/shelves';
  return '/';
}
