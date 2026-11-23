import { test } from 'node:test';
import assert from 'node:assert/strict';
import { audioLabel, seasonOf } from './media.js';

test('audioLabel', () => {
  assert.equal(audioLabel({ language: 'en', channels: 6 }), 'English · 5.1');
  assert.equal(audioLabel({ language: 'he', channels: 2, label: 'Commentary' }), 'Hebrew · Stereo · Commentary');
  assert.equal(audioLabel({ channels: 3 }), 'Unknown language · 3 channels');
});

test('seasonOf', () => {
  assert.equal(seasonOf('tt0903747-s01e04'), 1);
  assert.equal(seasonOf('tt0903747-s12e101'), 12);
  assert.equal(seasonOf('tt0113277'), 0);
  assert.equal(seasonOf(undefined), 0);
});
