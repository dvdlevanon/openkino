// The server's home rows, up-next reasons and genres, worded in the
// interface's language from their kind and arguments; the server's English
// is the fallback. Pure, tested with `node --test`.
import { t, has } from './i18n.js';

// slug is a genre's id from its English name, as the server makes it.
export function slug(name) {
  return String(name).toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
}

// genreName is a genre in the interface's language, by id (or English name).
export function genreName(idOrName, name = idOrName) {
  const key = 'genre.' + slug(idOrName);
  return has(key) ? t(key) : name;
}

// genreNames are a title's genres (English names) in the interface's language.
export const genreNames = (names = []) => names.map((n) => genreName(n));

const args = (x) => ({ ...(x.args || {}), genre: x.args?.genre ? genreName(x.args.genre, x.args.genre_name) : '' });

// rowLabel, rowReason and itemReason word a home row and an item in it.
export function rowLabel(row) {
  const key = `row.${row.kind}.label`;
  return has(key) ? t(key, args(row)) : row.label;
}
export function rowReason(row) {
  const key = `row.${row.kind}.reason`;
  return has(key) ? t(key, args(row)) : row.reason;
}
// A card repeats nothing its row's heading already says.
const saidByRow = new Set(['director', 'actor', 'genre-decade']);
export function itemReason(it, row) {
  if (saidByRow.has(row.kind)) return '';
  const key = `row.${row.kind}.item`;
  return has(key) && (it.args || row.kind !== 'next-episode') ? t(key, args({ args: { ...row.args, ...it.args } })) : it.reason;
}

// journeyLabel and journeyReason word a journey; groupName a group of a
// kind (an era's decade).
export function journeyLabel(j) {
  const key = `journeys.label.${j.kind}`;
  return has(key) ? t(key, args(j)) : j.label;
}
export function journeyReason(j) {
  const key = `journeys.reason.${j.kind}`;
  return has(key) ? t(key, { ...args(j), count: Number(j.args?.count ?? j.count) }) : j.reason;
}
export function groupName(kind, id) {
  return kind === 'era' ? t('journeys.decade', { decade: id }) : id;
}

// upNextReason words why a title page suggests another title.
export function upNextReason(it) {
  const key = `upnext.${it.reason_kind}`;
  return it.reason_kind && has(key) ? t(key, args(it)) : it.reason;
}

// episodeName words the server's "S1 E4: Title" in the interface's language.
export function episodeName(s) {
  const m = /^S(\d+) E(\d+)(.*)$/s.exec(s || '');
  return m ? t('ep.short', { season: m[1], episode: m[2] }) + m[3] : s || '';
}

// spokenName words a file-style name ("Lost S01E04 - Title", "Lost (2004)
// S01") in the interface's language: the padding zeros are for files.
export function spokenName(s) {
  const ep = /^(.+) S(\d{2,})E(\d{2,})(?: - (.+))?$/s.exec(s || '');
  if (ep) return `${ep[1]} ${t('ep.short', { season: +ep[2], episode: +ep[3] })}${ep[4] ? ': ' + ep[4] : ''}`;
  const season = /^(.+) S(\d{2,})$/s.exec(s || '');
  return season ? `${season[1]} · ${t('series.season', { n: +season[2] })}` : s || '';
}

// kindName is "Series" for a series (movies say nothing).
export const kindName = (kind) => (kind === 'series' ? t('kind.series') : '');

// listArgs are a list shelf's arguments for its words: its decade, and
// its genre in the interface's language.
const listArgs = (s) => ({ name: s.label, decade: Number(s.args?.decade), genre: s.args?.genre ? genreName(s.args.genre) : '' });

// shelfLabel names a shelf: a list by its kind, a person by their name.
export function shelfLabel(s) {
  const list = s.args?.list;
  if (s.kind === 'list' && list && has('shelves.list.' + list)) return t('shelves.list.' + list, listArgs(s));
  return s.label;
}
// shelfReason says what a shelf holds.
export function shelfReason(s) {
  const key = s.kind === 'list' ? 'shelves.reason.' + s.args?.list : 'shelves.reason.' + s.kind;
  return has(key) ? t(key, listArgs(s)) : '';
}
