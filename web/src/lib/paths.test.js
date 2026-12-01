import { test } from 'node:test';
import assert from 'node:assert/strict';
import { match, query, links, isAppPath, above } from './paths.js';

test('match', () => {
  assert.deepEqual(match('/', '/'), {});
  assert.deepEqual(match('/title/:id', '/title/tt0113277'), { id: 'tt0113277' });
  assert.deepEqual(match('/watch/:v', '/watch/tt0903747-s01e04/'), { v: 'tt0903747-s01e04' });
  assert.deepEqual(match('/person/:id', '/person/nm%200'), { id: 'nm 0' });
  assert.equal(match('/title/:id', '/title'), null);
  assert.equal(match('/title/:id', '/person/nm1'), null);
  assert.equal(match('/title/:id', '/title/%E0%A4%A'), null);
});

test('query and links', () => {
  assert.equal(query({ a: 1, b: '', c: undefined, d: false, e: 'x y' }), '?a=1&e=x+y');
  assert.equal(query({}), '');
  assert.equal(links.title('ok-1/2'), '/title/ok-1%2F2');
  assert.equal(links.page('tt0113277', 'tt0113277'), '/title/tt0113277');
  assert.equal(links.page('tt0903747', 'tt0903747-s02e04'), '/title/tt0903747?season=2');
  assert.equal(links.page('tt0113277'), '/title/tt0113277');
  assert.equal(links.watch('tt1-s01e04', 65), '/watch/tt1-s01e04?t=65');
  assert.equal(links.watch('tt1'), '/watch/tt1');
  assert.equal(links.browse({ genre: 'crime', decade: 1990 }), '/browse?genre=crime&decade=1990');
  assert.equal(links.series(), '/series');
  assert.equal(links.series('watching', 'name'), '/series?status=watching&sort=name');
  assert.equal(links.journeys(), '/journeys');
  assert.equal(links.journeys('era'), '/journeys/era');
  assert.equal(links.journeys('era', '1990'), '/journeys/era/1990');
  assert.equal(links.journey('director-nm0000233'), '/journey/director-nm0000233');
  assert.equal(links.play({ id: 'tt1', kind: 'movie' }), '/watch/tt1');
  assert.equal(links.play({ id: 'tt2', kind: 'series' }), '/title/tt2');
});

test('isAppPath', () => {
  assert.ok(isAppPath('/title/tt1'));
  assert.ok(isAppPath('/'));
  assert.ok(isAppPath('/imaginary'));
  assert.ok(!isAppPath('/img/title/tt1/poster.jpg'));
  assert.ok(!isAppPath('/media/tt1/video'));
  assert.ok(!isAppPath('/api'));
});

test('above', () => {
  assert.equal(above('/journeys/eras/1990s'), '/journeys/eras');
  assert.equal(above('/journeys/directors'), '/journeys');
  assert.equal(above('/journey/director-nm1'), '/journeys');
  assert.equal(above('/shelf/director-nm1'), '/shelves');
  assert.equal(above('/title/tt1'), '/');
});
