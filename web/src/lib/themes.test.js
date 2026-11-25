import { test } from 'node:test';
import assert from 'node:assert/strict';
import { themes, themeOf, defaultTheme, sizeOf } from './themes.js';

test('a profile sees its own theme, else its colour', () => {
  assert.equal(themeOf({ color: '#7FB7E8', theme: 'candy' }), 'candy');
  assert.equal(themeOf({ color: '#7FB7E8', theme: '' }), 'night');
  assert.equal(themeOf({ color: '#7fb7e8' }), 'night');
  assert.equal(themeOf({ color: '#123456', theme: '' }), defaultTheme);
  assert.equal(themeOf({ color: '#F28DB2', theme: 'gone' }), 'candy');
  assert.equal(themeOf(null), defaultTheme);
});

test('one theme per colour', () => {
  assert.equal(new Set(themes.map((t) => t.color)).size, themes.length);
  assert.equal(new Set(themes.map((t) => t.id)).size, themes.length);
});

test('a profile sees its own size, else normal', () => {
  assert.equal(sizeOf({ ui_size: 'large' }), 'large');
  assert.equal(sizeOf({ ui_size: 'small' }), 'small');
  assert.equal(sizeOf({ ui_size: '' }), 'normal');
  assert.equal(sizeOf({ ui_size: 'huge' }), 'normal');
  assert.equal(sizeOf(null), 'normal');
});
