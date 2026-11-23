import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ms, line, parse, active } from './vtt.js';

test('ms', () => {
  assert.equal(ms('00:00:01.200'), 1200);
  assert.equal(ms('01:02:03.456'), 3723456);
  assert.equal(ms('02:03.5'), 123500);
  assert.equal(ms('00:00:01,250'), 1250);
});

test('line', () => {
  assert.deepEqual(line('plain'), [{ text: 'plain', i: false, b: false, u: false }]);
  assert.deepEqual(line('a <i>b</i> c'), [
    { text: 'a ', i: false, b: false, u: false },
    { text: 'b', i: true, b: false, u: false },
    { text: ' c', i: false, b: false, u: false },
  ]);
  assert.deepEqual(line('<v Walt>Say my <b>name</b> &amp; go'), [
    { text: 'Say my ', i: false, b: false, u: false },
    { text: 'name', i: false, b: true, u: false },
    { text: ' & go', i: false, b: false, u: false },
  ]);
  assert.deepEqual(line('<00:00:01.000>x<c.red>y</c> &#x5D0;&lt;'), [{ text: 'xy א<', i: false, b: false, u: false }]);
});

test('parse', () => {
  const vtt = '﻿WEBVTT\r\n\r\nNOTE a comment --> not a cue\r\n\r\n1\r\n00:00:00.200 --> 00:00:00.900 align:start\r\nאל תיקשר\r\nשאתה\r\n\r\n00:00:02.000 --> 00:00:01.000\r\nbackwards\r\n\r\n00:00:01.000 --> 00:00:01.600\r\n<i>two</i>\r\n';
  const cues = parse(vtt);
  assert.equal(cues.length, 2);
  assert.equal(cues[0].start, 200);
  assert.equal(cues[0].end, 900);
  assert.equal(cues[0].lines.length, 2);
  assert.equal(cues[0].lines[0][0].text, 'אל תיקשר');
  assert.equal(cues[1].lines[0][0].i, true);
});

test('active', () => {
  const cues = [
    { start: 0, end: 1000 },
    { start: 500, end: 3000 },
    { start: 2000, end: 2500 },
    { start: 4000, end: 5000 },
  ];
  assert.deepEqual(active(cues, 600), [cues[0], cues[1]]);
  assert.deepEqual(active(cues, 1000), [cues[1]]); // an end is exclusive
  assert.deepEqual(active(cues, 2200), [cues[1], cues[2]]);
  assert.deepEqual(active(cues, 3500), []);
  assert.deepEqual(active(cues, 4000), [cues[3]]);
  assert.deepEqual(active([], 1), []);
});
