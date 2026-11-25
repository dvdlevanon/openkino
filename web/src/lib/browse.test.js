import { test } from 'node:test';
import assert from 'node:assert/strict';
import { read, write, apiParams, flip, switched, has, fold } from './browse.js';

const q = (s) => new URLSearchParams(s);

test('read: conditions on and off, the match, the older parameters', () => {
  assert.deepEqual(read(q('f=genre:action&off=decade:1990&match=any')), {
    conds: [{ field: 'genre', value: 'action', on: true }, { field: 'decade', value: '1990', on: false }],
    match: 'any',
  });
  assert.deepEqual(read(q('genre=crime&kind=movie')), { conds: [{ field: 'genre', value: 'crime', on: true }], match: 'all' });
  // Unknown fields, empty values and repeats are dropped.
  assert.deepEqual(read(q('f=rating:9&f=genre:&f=genre:action&off=genre:action&genre=action')).conds, [{ field: 'genre', value: 'action', on: true }]);
  // A person id with a colon-free value; a company id with a dash.
  assert.deepEqual(read(q('f=person:nm0000134&f=company:tmdb-508')).conds.map((c) => c.value), ['nm0000134', 'tmdb-508']);
});

test('write: f, off and match, keeping the rest, dropping the older parameters', () => {
  const conds = [{ field: 'genre', value: 'action', on: true }, { field: 'decade', value: '1990', on: false }];
  assert.equal(write(q('kind=movie&genre=crime&page=2'), conds, 'any').toString(), 'kind=movie&page=2&f=genre%3Aaction&off=decade%3A1990&match=any');
  assert.equal(write(q(''), [], 'all').toString(), '');
  // A round trip.
  assert.deepEqual(read(write(q(''), conds, 'any')), { conds, match: 'any' });
});

test('apiParams: only what is on; OR only with two or more', () => {
  const conds = [{ field: 'genre', value: 'action', on: true }, { field: 'person', value: 'nm1', on: false }, { field: 'decade', value: '1990', on: true }];
  assert.equal(apiParams(conds, 'any').toString(), 'f=genre%3Aaction&f=decade%3A1990&match=any');
  assert.equal(apiParams(conds, 'all').toString(), 'f=genre%3Aaction&f=decade%3A1990');
  assert.equal(apiParams(switched(conds, 2), 'any').toString(), 'f=genre%3Aaction');
});

test('flip, switched, has', () => {
  let conds = flip([], 'decade', 1990);
  assert.deepEqual(conds, [{ field: 'decade', value: '1990', on: true }]);
  assert.ok(has(conds, 'decade', 1990));
  conds = switched(conds, 0);
  assert.equal(conds[0].on, false);
  assert.ok(has(conds, 'decade', '1990')); // off is still there
  assert.deepEqual(flip(conds, 'decade', '1990'), []);
});

test('fold', () => {
  assert.equal(fold('Penélope Cruz'), 'penelope cruz');
  assert.ok(fold('Robert De Niro').includes(fold('de nir')));
});
