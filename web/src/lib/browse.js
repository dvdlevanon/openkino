// Browse's conditions: genres, decades, years, people and companies, each
// on or off, joined all with AND or all with OR. They live in the URL:
//   f=genre:action   a condition, on
//   off=decade:1990  a condition, off (kept, not applied)
//   match=any        OR (AND is the default)
// The older genre=, decade=, year=, person= and company= (links from home,
// bookmarks) read as conditions that are on. Pure, tested with `node --test`.

export const fields = ['genre', 'decade', 'year', 'person', 'company'];

export const key = (c) => `${c.field}:${c.value}`;

function parse(s, on) {
  const i = s.indexOf(':');
  const field = s.slice(0, i);
  const value = s.slice(i + 1);
  return i > 0 && value && fields.includes(field) ? { field, value, on } : null;
}

// read is the conditions and the match of a query (URLSearchParams).
export function read(q) {
  const conds = [];
  const add = (c) => {
    if (c && !conds.some((x) => key(x) === key(c))) conds.push(c);
  };
  for (const s of q.getAll('f')) add(parse(s, true));
  for (const s of q.getAll('off')) add(parse(s, false));
  for (const field of fields) {
    const v = q.get(field);
    if (v) add({ field, value: v, on: true });
  }
  return { conds, match: q.get('match') === 'any' ? 'any' : 'all' };
}

// write puts conds and match into a copy of q, in their order, dropping
// the older single parameters.
export function write(q, conds, match) {
  const next = new URLSearchParams(q);
  for (const k of ['f', 'off', 'match', ...fields]) next.delete(k);
  for (const c of conds) next.append(c.on ? 'f' : 'off', key(c));
  if (match === 'any') next.set('match', 'any');
  return next;
}

// apiParams are the conditions that are on, and the match, for
// /api/titles. Two or more conditions are needed for OR to mean anything.
export function apiParams(conds, match) {
  const p = new URLSearchParams();
  const on = conds.filter((c) => c.on);
  for (const c of on) p.append('f', key(c));
  if (match === 'any' && on.length > 1) p.set('match', 'any');
  return p;
}

// has reports whether conds hold field:value (on or off).
export const has = (conds, field, value) => conds.some((c) => c.field === field && c.value === String(value));

// flip adds field:value (on), or takes it out when it is there.
export function flip(conds, field, value) {
  value = String(value);
  return has(conds, field, value)
    ? conds.filter((c) => !(c.field === field && c.value === value))
    : [...conds, { field, value, on: true }];
}

// switched turns condition i on or off.
export const switched = (conds, i) => conds.map((c, j) => (j === i ? { ...c, on: !c.on } : c));

// fold folds a name for typing to find it: no case, no accents.
export const fold = (s) => (s || '').normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase('en');
