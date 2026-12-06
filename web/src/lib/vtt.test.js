import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ms, line, parse, active, isRTL, reversed, swapEdges } from './vtt.js';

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
  assert.equal(cues[0].lines[0].runs[0].text, 'אל תיקשר');
  assert.equal(cues[0].lines[0].rtl, true);
  assert.equal(cues[1].lines[0].runs[0].i, true);
  assert.equal(cues[1].lines[0].rtl, false);
});

test('isRTL', () => {
  assert.equal(isRTL('מה קרה?'), true);
  assert.equal(isRTL('Netflix זה כל מה שיש'), true);
  assert.equal(isRTL('He said שלום.'), false);
  assert.equal(isRTL('مرحبا!'), true);
  assert.equal(isRTL('...?!'), false);
});

test('swapEdges', () => {
  assert.equal(swapEdges('?מה קרה'), 'מה קרה?');
  assert.equal(swapEdges('?אתה בא -'), '- אתה בא?');
  assert.equal(swapEdges('<i>!בוא נלך</i>'), '<i>בוא נלך!</i>');
  assert.equal(swapEdges('.ואז הלכנו...'), '...ואז הלכנו.');
  assert.equal(swapEdges('טום &amp; ג׳רי'), 'טום &amp; ג׳רי');
  assert.equal(swapEdges('?!'), '?!');
});

// A file written for a left-to-right player gets its punctuation back at
// the end of each Hebrew line; a right one, or an English one, is kept.
test('parse fixes reversed right-to-left files', () => {
  const texts = (vtt) => parse(vtt).map((c) => c.lines.map((l) => l.runs.map((r) => r.text).join('')).join('|'));
  const vtt = (...lines) => 'WEBVTT\n' + lines.map((l, i) => `\n00:00:0${i}.000 --> 00:00:0${i}.900\n${l}\n`).join('');
  assert.deepEqual(texts(vtt('?מה קרה', '.אני נוסע\n?אתה בא -', 'Hello.')), ['מה קרה?', 'אני נוסע.|- אתה בא?', 'Hello.']);
  assert.deepEqual(texts(vtt('מה קרה?', '...ואז הלכנו.', '- כן.')), ['מה קרה?', '...ואז הלכנו.', '- כן.']);
  assert.deepEqual(texts(vtt('...and then', 'Fine.')), ['...and then', 'Fine.']);
  assert.equal(reversed([{ text: ['?מה'] }, { text: ['כן.'] }, { text: ['.לא'] }]), true);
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
