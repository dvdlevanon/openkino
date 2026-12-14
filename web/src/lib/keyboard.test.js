import { test } from 'node:test';
import assert from 'node:assert/strict';
import { layouts, choices, next, put, erase, keep } from './keyboard.js';

test('every layout has rows of single characters', () => {
  for (const [code, l] of Object.entries(layouts)) {
    assert.ok(l.rows.length >= 4, code);
    for (const row of l.rows) for (const k of row) assert.equal(Array.from(k).length, 1, `${code}: ${k}`);
  }
});

test('choices: the interface language first, then the offered ones with a layout', () => {
  assert.deepEqual(choices('he', ['en', 'he']), ['he', 'en']);
  assert.deepEqual(choices('en', ['en', 'he', 'fr']), ['en', 'he']);
  assert.deepEqual(choices('fr', ['fr']), ['en']);
  assert.deepEqual(choices('en'), ['en']);
});

test('next goes round', () => {
  assert.equal(next(['he', 'en'], 'he'), 'en');
  assert.equal(next(['he', 'en'], 'en'), 'he');
  assert.equal(next(['en'], 'en'), 'en');
  assert.equal(next(['he', 'en'], 'fr'), 'he');
});

test('put types over the selection', () => {
  assert.deepEqual(put('Het', 2, 2, 'a'), { value: 'Heat', caret: 3 });
  assert.deepEqual(put('Hxxt', 1, 3, 'ea'), { value: 'Heat', caret: 3 });
  assert.deepEqual(put('', 0, 0, 'ה'), { value: 'ה', caret: 1 });
  assert.deepEqual(put('abc', 3, 3, 'd', 3), { value: 'abc', caret: 3 });
  assert.deepEqual(put('abc', 1, 2, 'd', 3), { value: 'adc', caret: 2 });
});

test('erase deletes the selection or the character before the caret', () => {
  assert.deepEqual(erase('Heat', 4, 4), { value: 'Hea', caret: 3 });
  assert.deepEqual(erase('Heat', 1, 3), { value: 'Ht', caret: 1 });
  assert.deepEqual(erase('Heat', 0, 0), { value: 'Heat', caret: 0 });
  assert.deepEqual(erase('a🦁', 3, 3), { value: 'a', caret: 1 });
});

test('keep stays inside the viewport', () => {
  assert.deepEqual(keep(10, 10, 100, 50, 800, 600), { x: 10, y: 10 });
  assert.deepEqual(keep(-20, 700, 100, 50, 800, 600), { x: 0, y: 550 });
  assert.deepEqual(keep(790, -5, 100, 50, 800, 600), { x: 700, y: 0 });
});
