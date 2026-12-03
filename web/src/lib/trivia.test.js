import { test } from 'node:test';
import assert from 'node:assert/strict';
import { groups, money, paragraphs } from './trivia.js';

test('groups: by kind, in order, unknown kinds left out', () => {
  const g = groups([
    { kind: 'box-office', amount: 1 },
    { kind: 'award', value: 'A', year: 1973 },
    { kind: 'mystery', value: '?' },
    { kind: 'award', value: 'B' },
    { kind: 'set-in', value: 'LA' },
  ]);
  assert.deepEqual(g.map((x) => [x.kind, x.items.length]), [['award', 2], ['set-in', 1], ['box-office', 1]]);
  assert.deepEqual(groups(), []);
});

test('money', () => {
  assert.equal(money(60000000, 'USD', 'en'), '$60M');
  assert.equal(money(187436818, 'USD', 'en'), '$187.4M');
  assert.match(money(5e6, 'EUR', 'en'), /€5M/);
  assert.match(money(1234, 'XXX-bad', 'en'), /1,234/);
});

test('paragraphs', () => {
  assert.deepEqual(paragraphs('One.\n\n  Two. \n'), ['One.', 'Two.']);
  assert.deepEqual(paragraphs(), []);
});
