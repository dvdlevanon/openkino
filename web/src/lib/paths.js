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
  person: (id) => '/person/' + seg(id),
  company: (id) => '/company/' + seg(id),
  browse: (params = {}) => '/browse' + query(params),
  search: (q) => '/search' + query({ q }),
  history: () => '/history',
  queue: () => '/queue',
  admin: () => '/admin',
  watch: (videoId, from) => '/watch/' + seg(videoId) + query({ t: from }),
};

// An app link is a same-origin path the client routes; media, pictures and
// the API are plain downloads.
export function isAppPath(path) {
  return !/^\/(api|media|img|assets)(\/|$)/.test(path);
}
