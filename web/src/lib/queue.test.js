import { test } from 'node:test';
import assert from 'node:assert/strict';
import { toFront, move, duration, size } from './queue.js';

test('toFront keeps both orders', () => {
  const ids = ['a', 'b-s01e01', 'c', 'b-s01e02'];
  assert.deepEqual(toFront(ids, (id) => id.startsWith('b-')), ['b-s01e01', 'b-s01e02', 'a', 'c']);
  assert.deepEqual(toFront(ids, () => false), ids);
});

test('move up, down, and not past the ends', () => {
  const ids = ['a', 'b', 'c'];
  assert.deepEqual(move(ids, 1, -1), ['b', 'a', 'c']);
  assert.deepEqual(move(ids, 1, 1), ['a', 'c', 'b']);
  assert.deepEqual(move(ids, 0, -1), ['a', 'b', 'c']);
  assert.deepEqual(move(ids, 2, 1), ['a', 'b', 'c']);
  assert.deepEqual(move(ids, 2, -5), ['c', 'a', 'b']);
  assert.deepEqual(ids, ['a', 'b', 'c'], 'the input is not changed');
});

test('duration and size', () => {
  assert.equal(duration(20000), 'under a minute');
  assert.equal(duration(45 * 60000), '45m');
  assert.equal(duration(125 * 60000), '2h 05m');
  assert.equal(size(4.1 * 2 ** 30), '4.1 GB');
  assert.equal(size(350 * 2 ** 20), '350 MB');
});
