import { test } from 'node:test';
import assert from 'node:assert/strict';
import { themes, themeOf, defaultTheme, zoomOf, zoomBy, zoomMin, zoomMax, zoomPresets } from './themes.js';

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

test('a profile sees its own zoom, else 100', () => {
  assert.equal(zoomOf({ ui_zoom: 125 }), 125);
  assert.equal(zoomOf({ ui_zoom: 30 }), 30);
  assert.equal(zoomOf({ ui_zoom: 0 }), 100);
  assert.equal(zoomOf({ ui_zoom: 900 }), 100);
  assert.equal(zoomOf({}), 100);
  assert.equal(zoomOf(null), 100);
});

test('zoomBy steps to the next multiple of 10, within the bounds', () => {
  assert.equal(zoomBy(100, 1), 110);
  assert.equal(zoomBy(100, -1), 90);
  assert.equal(zoomBy(125, 1), 130);
  assert.equal(zoomBy(125, -1), 120);
  assert.equal(zoomBy(zoomMax, 1), zoomMax);
  assert.equal(zoomBy(zoomMin, -1), zoomMin);
  assert.equal(zoomBy(35, -1), zoomMin);
});

test('five presets, 100 among them, inside the bounds', () => {
  assert.equal(zoomPresets.length, 5);
  assert.ok(zoomPresets.includes(100));
  assert.ok(zoomPresets.every((z) => z >= zoomMin && z <= zoomMax));
});
