import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fontSize, shadow } from './substyle.js';

test('fontSize', () => {
  assert.equal(fontSize({ size_percent: 100 }), 'calc(5vh * 1 / var(--zoom, 1))');
  assert.equal(fontSize({ size_percent: 150 }), 'calc(5vh * 1.5 / var(--zoom, 1))');
  assert.equal(fontSize({}), 'calc(5vh * 1 / var(--zoom, 1))');
});

test('shadow', () => {
  assert.equal(shadow(0), '0 1px 3px rgba(0, 0, 0, 0.8)');
  const s = shadow(2);
  assert.ok(s.startsWith('2px 0px 0 #000, -2px 0px 0 #000'));
  assert.equal(s.match(/#000/g).length, 8);
});
