import { test } from 'node:test';
import assert from 'node:assert/strict';
import { offset, apply, subtitleTime, nudge, HOLD, SLIDE } from './syncmap.js';

const s = (x) => Math.round(x * 1000);
// The same sample as internal/syncmap: +1 s sliding to +3 s between 10 s
// and 20 s, holding +3 s until a jump to -2 s at 40 s.
const sample = [
  { at_ms: s(10), offset_ms: s(1), mode: SLIDE },
  { at_ms: s(20), offset_ms: s(3), mode: HOLD },
  { at_ms: s(40), offset_ms: s(-2), mode: HOLD },
];

test('offset matches the server', () => {
  for (const [at, want] of [
    [0, s(1)], [s(10), s(1)], [s(12.5), s(1.5)], [s(15), s(2)], [s(16), 2200], [19999, 3000],
    [s(20), s(3)], [s(30), s(3)], [39999, s(3)], [s(40), s(-2)], [s(3600), s(-2)],
  ]) {
    assert.equal(offset(sample, at), want, `offset(${at})`);
  }
  assert.equal(offset([], s(5)), 0);
});

test('apply matches the server', () => {
  const cues = [
    { start: s(1), end: s(2), text: 'before' },
    { start: s(15), end: s(16), text: 'sliding' },
    { start: s(25), end: s(27.5), text: 'holding' },
    { start: s(38), end: s(41), text: 'across the jump' },
    { start: s(50), end: s(52), text: 'after' },
  ];
  assert.deepEqual(apply(sample, cues).map((c) => [c.start, c.end, c.text]), [
    [s(2), s(3), 'before'],
    [s(17), 18200, 'sliding'],
    [s(28), s(30.5), 'holding'],
    [s(41), s(44), 'across the jump'],
    [s(48), s(50), 'after'],
  ]);
  assert.equal(cues[0].start, s(1), 'input unchanged');
  const early = [{ at_ms: 0, offset_ms: s(-2), mode: HOLD }];
  assert.deepEqual(apply(early, [{ start: 500, end: s(1) }, { start: 1500, end: s(3) }, { start: s(10), end: s(11) }]), [
    { start: 0, end: s(1) },
    { start: s(8), end: s(9) },
  ]);
});

test('subtitleTime inverts the map', () => {
  assert.equal(subtitleTime([], s(5)), s(5));
  assert.equal(subtitleTime(sample, s(2)), s(1)); // before the first anchor: +1
  assert.equal(subtitleTime(sample, s(17)), s(15)); // in the slide
  assert.equal(subtitleTime(sample, s(33)), s(30)); // holding +3
  assert.equal(subtitleTime([{ at_ms: 0, offset_ms: s(2), mode: HOLD }], s(1)), 0); // never before 0
});

test('nudge adds an anchor, then changes it', () => {
  let m = nudge([], s(600), 100);
  assert.deepEqual(m, [{ at_ms: s(600), offset_ms: 100, mode: HOLD }]);
  m = nudge(m, s(605), 100); // near: the same anchor
  assert.deepEqual(m, [{ at_ms: s(600), offset_ms: 200, mode: HOLD }]);
  m = nudge(m, s(1200.2), 1000); // far: a new one, from the offset there
  assert.deepEqual(m, [
    { at_ms: s(600), offset_ms: 200, mode: HOLD },
    { at_ms: s(1200), offset_ms: 1200, mode: HOLD },
  ]);
  m = nudge(m, s(10.2), -500); // before the first: a new first anchor
  assert.deepEqual(m[0], { at_ms: s(10), offset_ms: -300, mode: HOLD });
  assert.equal(m.length, 3);
  // The old map is not changed.
  const before = [{ at_ms: 0, offset_ms: 0, mode: HOLD }];
  nudge(before, 0, 100);
  assert.equal(before[0].offset_ms, 0);
});
