import { test } from 'node:test';
import assert from 'node:assert/strict';
import { runtime, clock, clockTenths, percent, left, status, meta, srcset, src, tint, initials, langLabel } from './format.js';

test('runtime and clock', () => {
  assert.equal(runtime(170), '2h 50m');
  assert.equal(runtime(65), '1h 05m');
  assert.equal(runtime(48), '48m');
  assert.equal(runtime(0), '');
  assert.equal(clock(6312000), '1:45:12');
  assert.equal(clock(247900), '4:07');
  assert.equal(clock(-5), '0:00');
  assert.equal(clockTenths(500), '0:00.5');
  assert.equal(clockTenths(6312999), '1:45:12.9');
});

test('progress', () => {
  const p = { position_ms: 6300000, duration_ms: 10200000, watched: false };
  assert.equal(percent(p), 62);
  assert.equal(left(p), '1h 05m left');
  assert.equal(status(p), '1h 05m left');
  assert.equal(status({ ...p, watched: true }), 'Watched');
  assert.equal(percent({ ...p, watched: true }), 100);
  assert.equal(status({ position_ms: 0, duration_ms: 1000 }), '');
  assert.equal(left({ position_ms: 1990, duration_ms: 2000 }), 'under a minute left');
  assert.equal(percent(undefined), 0);
  assert.equal(percent({ position_ms: 5, duration_ms: 0 }), 0);
});

test('meta', () => {
  assert.equal(meta(1995, '', 'Crime', undefined, 0, '2h 50m'), '1995 · Crime · 2h 50m');
});

test('images', () => {
  const img = { original: '/o.jpg', 200: '/a.jpg', 400: '/b.jpg', 800: '/c.jpg' };
  assert.equal(srcset(img), '/a.jpg 200w, /b.jpg 400w, /c.jpg 800w');
  assert.equal(src(img, 300), '/b.jpg');
  assert.equal(src(img, 2000), '/c.jpg');
  assert.equal(src({ original: '/o.png' }, 100), '/o.png');
  assert.equal(srcset({ original: '/o.png' }), undefined);
  assert.equal(src(undefined, 1), undefined);
});

test('tint and initials', () => {
  assert.equal(tint('tt0113277'), tint('tt0113277'));
  assert.match(tint('x'), /^#[0-9A-F]{6}$/);
  assert.equal(initials('Robert De Niro'), 'RN');
  assert.equal(initials('Cher'), 'C');
  assert.equal(initials('  '), '?');
  assert.equal(initials('אל פצ׳ינו'), 'אפ');
});

test('langLabel', () => {
  assert.equal(langLabel('en'), 'EN');
  assert.equal(langLabel('he'), 'עב');
  assert.equal(langLabel('fr'), 'FR');
});
