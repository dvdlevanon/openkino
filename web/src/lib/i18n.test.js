import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { catalogs, t, setLocale, locale, dir, isRTL } from './i18n.js';
import { rowLabel, rowReason, itemReason, upNextReason, genreName, slug, shelfLabel, shelfReason, episodeName, spokenName } from './words.js';
import { runtime, left, meta } from './format.js';

const src = join(dirname(fileURLToPath(import.meta.url)), '..');

test('every language has every key, and no other', () => {
  const en = Object.keys(catalogs.en).sort();
  for (const [lang, c] of Object.entries(catalogs)) {
    const keys = Object.keys(c).sort();
    assert.deepEqual(keys.filter((k) => !en.includes(k)), [], `${lang} has keys English lacks`);
    assert.deepEqual(en.filter((k) => !keys.includes(k)), [], `${lang} lacks keys`);
  }
});

test('every message renders, with any arguments', () => {
  const args = new Proxy({}, { get: (_, k) => (k === 'genre' ? 'Drama' : '2') });
  for (const [lang, c] of Object.entries(catalogs)) {
    for (const [k, m] of Object.entries(c)) {
      const s = typeof m === 'function' ? m(args) : m;
      assert.equal(typeof s, 'string', `${lang} ${k}`);
      assert.ok(!s.includes('undefined') && !s.includes('[object'), `${lang} ${k}: ${s}`);
      // A placeholder in a plain string is never filled: such a message
      // must be a function of its arguments.
      assert.ok(!/\{\w+\}/.test(s), `${lang} ${k} shows a placeholder: ${s}`);
    }
  }
});

test('every key the screens use exists', () => {
  const files = [];
  const walk = (d) => {
    for (const f of readdirSync(d)) {
      const p = join(d, f);
      if (statSync(p).isDirectory()) walk(p);
      else if (/\.(svelte|js)$/.test(f) && !f.endsWith('.test.js') && !p.includes('messages')) files.push(p);
    }
  };
  walk(src);
  const missing = [];
  for (const f of files) {
    for (const m of readFileSync(f, 'utf8').matchAll(/\bt\(\s*'([a-z0-9.:()_-]+)'\s*[,)]/g)) {
      if (!(m[1] in catalogs.en)) missing.push(`${f.slice(src.length)}: ${m[1]}`);
    }
  }
  assert.deepEqual(missing, []);
});

test('setLocale', () => {
  try {
    assert.equal(setLocale('he'), 'he');
    assert.equal(locale(), 'he');
    assert.equal(dir(), 'rtl');
    assert.equal(t('nav.home'), 'בית');
    assert.equal(t('browse.count', { n: 1 }), 'סרט או סדרה אחת');
    assert.equal(t('browse.count', { n: 3 }), '3 סרטים וסדרות');
    assert.equal(runtime(170), 'שעתיים ו־50 דק׳');
    assert.equal(left({ duration_ms: 3_600_000, position_ms: 1_200_000 }), 'עוד 40 דק׳');
    assert.equal(runtime(60), 'שעה');
    assert.equal(episodeName('S3 E7: The Bear'), 'עונה 3 פרק 7: The Bear');
    assert.equal(spokenName('Lost S02E03'), 'Lost עונה 2 פרק 3');
    assert.ok(/^.1995. · .שעה.$/.test(meta(1995, runtime(60)))); // each part isolated
    assert.equal(t('no.such.key'), 'no.such.key');
    assert.equal(setLocale('fr'), 'en'); // no translation: English
    assert.equal(dir(), 'ltr');
    assert.equal(t('nav.home'), 'Home');
    assert.equal(spokenName('Breaking Bad S01E04 - Cancer Man'), 'Breaking Bad S1 E4: Cancer Man');
    assert.equal(spokenName('Lost S02E13'), 'Lost S2 E13');
    assert.equal(spokenName('Breaking Bad (2008) S01'), 'Breaking Bad (2008) · Season 1');
    assert.equal(spokenName('Heat (1995)'), 'Heat (1995)');
    assert.equal(t('subsqueue.episode', { title: 'Lost', s: 2, e: 3 }), 'Lost S2 E3');
    assert.ok(isRTL('he') && !isRTL('en'));
  } finally {
    setLocale('en');
  }
});

test('home rows and up next in the interface language, the server English as fallback', () => {
  const director = { kind: 'director', label: 'More from Michael Mann', reason: 'x', args: { person: 'Michael Mann', from: 'Heat' } };
  const decade = { kind: 'genre-decade', label: 'Unwatched 90s crime', reason: 'x', args: { genre: 'crime', genre_name: 'Crime', decade: '1990' } };
  const unknown = { kind: 'something-new', label: 'From the server', reason: 'Because' };
  assert.equal(rowLabel(director), 'More from Michael Mann');
  assert.equal(rowLabel(decade), 'Unwatched 90s crime');
  assert.equal(rowLabel(unknown), 'From the server');
  assert.equal(rowReason(unknown), 'Because');
  assert.equal(rowReason(director), 'Because you watched Heat');
  assert.equal(itemReason({ reason: 'Directed by Michael Mann, like Heat' }, director), ''); // the row says it
  assert.equal(itemReason({ reason: 'Added today', args: { days: '0' } }, { kind: 'recently-added', args: {} }), 'Added today');
  assert.equal(itemReason({ reason: 'Next: S1 E2' }, { kind: 'next-episode' }), 'Next: S1 E2'); // no args: the server's
  try {
    setLocale('he');
    assert.equal(rowLabel(director), 'עוד מאת Michael Mann');
    assert.equal(rowLabel(decade), 'פשע משנות ה־90 שעוד לא ראיתם');
    assert.equal(rowLabel({ ...decade, args: { ...decade.args, decade: '2000' } }), 'פשע משנות ה־2000 שעוד לא ראיתם');
    assert.equal(itemReason({ reason: 'Added 3 days ago', args: { days: '3' } }, { kind: 'recently-added', args: {} }), 'נוסף לפני 3 ימים');
    assert.equal(upNextReason({ reason: 'With Al Pacino', reason_kind: 'actor', args: { person: 'Al Pacino' } }), 'עם Al Pacino');
    assert.equal(upNextReason({ reason: 'Old server' }), 'Old server');
    assert.equal(genreName('science-fiction', 'Science Fiction'), 'מדע בדיוני');
    assert.equal(genreName('Science Fiction'), 'מדע בדיוני');
    assert.equal(genreName('made-up', 'Made Up'), 'Made Up');
  } finally {
    setLocale('en');
  }
  assert.equal(slug('Action & Adventure'), 'action-adventure');
});

test('list shelves by their kind, a new kind by the server\'s name', () => {
  const genre = { kind: 'list', label: 'Best of Science Fiction', args: { list: 'genre', genre: 'science-fiction' } };
  const palme = { kind: 'list', label: "Cannes: Palme d'Or", args: { list: 'palme-dor' } };
  const unknown = { kind: 'list', label: 'Some new list', args: { list: 'some-new-list' } };
  assert.equal(shelfLabel(genre), 'Best of Science Fiction');
  assert.equal(shelfReason(genre), 'The 50 best-rated films on IMDb in science fiction');
  assert.equal(shelfLabel(unknown), 'Some new list');
  assert.equal(shelfReason(unknown), '');
  try {
    setLocale('he');
    assert.equal(shelfLabel(genre), 'מדע בדיוני: הטובים ביותר');
    assert.equal(shelfLabel(palme), 'קאן: דקל הזהב');
  } finally {
    setLocale('en');
  }
});

test('every list the UI names has an about text and sources', async () => {
  const { listSources } = await import('./lists.js');
  const lists = Object.keys(catalogs.en).filter((k) => k.startsWith('shelves.list.')).map((k) => k.slice('shelves.list.'.length));
  assert.ok(lists.includes('criterion') && lists.includes('genre'));
  for (const l of lists) {
    assert.ok(catalogs.en['shelves.about.' + l], `no about for ${l}`);
    const s = listSources(l, { decade: 1970, genre: 'science-fiction' });
    assert.ok(s.length >= 2, `${l}: ${s.length} sources`);
    for (const x of s) {
      assert.ok(x.url.startsWith('https://') && catalogs.en['shelves.src.' + x.key], `${l}: ${x.key} ${x.url}`);
    }
  }
  assert.match(listSources('genre', { genre: 'science-fiction' })[0].url, /genres=sci-fi&/);
  assert.match(listSources('decade', { decade: '1970' })[0].url, /release_date=1970-01-01,1979-12-31/);
  assert.deepEqual(listSources('no-such-list'), []);
});
