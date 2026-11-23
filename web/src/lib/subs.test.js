import { test } from 'node:test';
import assert from 'node:assert/strict';
import { languages, candidates, chosen, isConfirmed, pickLanguage } from './subs.js';

const video = {
  default_subtitle_language: 'he',
  subtitles: [
    { file: 'subs/en.a.vtt', language: 'en', score: 0.75 },
    { file: 'subs/he.a.vtt', language: 'he', score: 0.6 },
    { file: 'subs/he.b.vtt', language: 'he', score: 0.9 },
  ],
  subtitle_choice: [{ language: 'he', file: 'subs/he.a.vtt', confirmed: true, scope: 'video' }],
};

test('languages, default first', () => {
  assert.deepEqual(languages(video), ['he', 'en']);
  assert.deepEqual(languages({ ...video, default_subtitle_language: 'fr' }), ['en', 'he']);
});

test('candidates and the chosen one', () => {
  assert.deepEqual(candidates(video, 'he').map((s) => s.file), ['subs/he.b.vtt', 'subs/he.a.vtt']);
  assert.equal(chosen(video, 'he').file, 'subs/he.a.vtt');
  assert.equal(chosen(video, 'en').file, 'subs/en.a.vtt');
  assert.equal(chosen(video, 'fr'), null);
  // A series default naming another episode's file: the best one here.
  const other = { ...video, subtitle_choice: [{ language: 'he', file: 'subs/he.other.vtt', confirmed: true, scope: 'series' }] };
  assert.equal(chosen(other, 'he').file, 'subs/he.b.vtt');
  assert.ok(isConfirmed(video, 'subs/he.a.vtt'));
  assert.ok(!isConfirmed(video, 'subs/he.b.vtt'));
});

test('pickLanguage', () => {
  assert.equal(pickLanguage(video, 'en'), 'en');
  assert.equal(pickLanguage(video, 'off'), 'off');
  assert.equal(pickLanguage(video, 'fr'), 'he');
  assert.equal(pickLanguage({ ...video, subtitles: [] }, 'he'), 'off');
});
