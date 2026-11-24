import { test } from 'node:test';
import assert from 'node:assert/strict';
import { letterOf, groupByLetter, barLetters } from './people.js';

test('letterOf', () => {
  assert.equal(letterOf('Al Pacino'), 'A');
  assert.equal(letterOf('édith Piaf'), 'E');
  assert.equal(letterOf('  Ørsted'), 'Ø');
  assert.equal(letterOf('50 Cent'), '#');
  assert.equal(letterOf(''), '#');
  assert.equal(letterOf('רוברט דה נירו'), 'ר');
});

test('groupByLetter and barLetters', () => {
  const groups = groupByLetter([{ name: '50 Cent' }, { name: 'Al Pacino' }, { name: 'Amy Brenneman' }, { name: 'Val Kilmer' }]);
  assert.deepEqual(groups.map((g) => [g.letter, g.people.length]), [['#', 1], ['A', 2], ['V', 1]]);
  const bar = barLetters(groups);
  assert.equal(bar.length, 27);
  assert.deepEqual(bar[0], { letter: 'A', on: true });
  assert.deepEqual(bar[1], { letter: 'B', on: false });
  assert.deepEqual(bar[26], { letter: '#', on: true });
});
