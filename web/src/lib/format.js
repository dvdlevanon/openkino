// Formatting for the screens. Pure functions, tested with `node --test`.
import { t, locale, dir } from './i18n.js';

// runtime is minutes as "2h 50m", "48m".
export function runtime(min) {
  if (!min) return '';
  const h = Math.floor(min / 60);
  const m = min % 60;
  return h ? t('time.hm', { h, m }) : t('time.m', { m });
}

// clock is milliseconds as "1:45:12" or "4:07".
export function clock(ms) {
  const t = Math.max(0, Math.floor((ms || 0) / 1000));
  const h = Math.floor(t / 3600);
  const m = Math.floor((t % 3600) / 60);
  const s = t % 60;
  const ss = String(s).padStart(2, '0');
  return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

// clockTenths is milliseconds as "1:45:12.3".
export function clockTenths(ms) {
  return clock(ms) + '.' + Math.floor((Math.max(0, ms || 0) % 1000) / 100);
}

// percent is how far into a video a progress is, 0-100.
export function percent(p) {
  if (!p) return 0;
  if (p.watched) return 100;
  if (!p.duration_ms) return 0;
  return Math.min(100, Math.max(0, Math.round((p.position_ms / p.duration_ms) * 100)));
}

// left is the time left of a progress: "1h 05m left", "32m left",
// "under a minute left".
export function left(p) {
  if (!p || !p.duration_ms) return '';
  const min = Math.floor((p.duration_ms - p.position_ms) / 60000);
  return min < 1 ? t('time.under-a-minute-left') : t('time.left', { time: runtime(min) });
}

// status is a progress in a word or two: "Watched", "32m left", "".
export function status(p) {
  if (!p) return '';
  if (p.watched) return t('status.watched');
  return p.position_ms > 0 ? left(p) : '';
}

// isolate keeps a text whole inside a line of another direction: "1.6 GB"
// in a Hebrew line (first strong isolate … pop directional isolate).
export const isolate = (s) => String.fromCharCode(0x2068) + s + String.fromCharCode(0x2069);

// meta joins the parts that are there with " · ", in their order also when
// the interface is written right to left.
export function meta(...parts) {
  const there = parts.filter((x) => x !== undefined && x !== null && x !== '' && x !== 0);
  return (dir() === 'rtl' && there.length > 1 ? there.map(isolate) : there).join(' · ');
}

// day is a moment's day as one says it: "Today", "Yesterday", "Sunday",
// "10 December", "10 December 2025".
export function day(iso, now = new Date()) {
  const d = new Date(iso);
  const midnight = (x) => Date.UTC(x.getFullYear(), x.getMonth(), x.getDate());
  const days = Math.round((midnight(now) - midnight(d)) / 86_400_000);
  if (days === 0) return t('day.today');
  if (days === 1) return t('day.yesterday');
  if (days > 1 && days < 7) return d.toLocaleDateString(locale(), { weekday: 'long' });
  const year = d.getFullYear() === now.getFullYear() ? undefined : 'numeric';
  return d.toLocaleDateString(locale() === 'en' ? 'en-GB' : locale(), { day: 'numeric', month: 'long', year });
}

// greeting is the hello for an hour of the day; name may be empty.
export function greeting(name, hour = new Date().getHours()) {
  const part = hour < 5 ? 'night' : hour < 12 ? 'morning' : hour < 17 ? 'afternoon' : 'evening';
  return t('hello.' + part, { name: name ? ', ' + name : '' });
}

// srcset is an image's resized copies as an <img srcset>.
export function srcset(img) {
  if (!img) return undefined;
  return Object.entries(img)
    .filter(([k]) => k !== 'original')
    .map(([w, url]) => `${url} ${w}w`)
    .join(', ') || undefined;
}

// src is an image's copy at least width wide, or its largest.
export function src(img, width) {
  if (!img) return undefined;
  const sizes = Object.keys(img).filter((k) => k !== 'original').map(Number).sort((a, b) => a - b);
  const w = sizes.find((x) => x >= width) ?? sizes.at(-1);
  return w ? img[String(w)] : img.original;
}

// tint is a steady colour for a title without a poster.
const tints = ['#3A2E4F', '#2F4A3E', '#4F3A2E', '#2E3F4F', '#4A2F3B', '#3F4A2E', '#2E4A4A', '#4F4A2E'];
export function tint(id) {
  let h = 0;
  for (const c of String(id)) h = (h * 31 + c.codePointAt(0)) >>> 0;
  return tints[h % tints.length];
}

// initials of a name: "Robert De Niro" → "RD".
// langLabel is a language's short name in its own script, for a small
// switch: "עב" for Hebrew, "EN" for English.
export function langLabel(code) {
  let name = code;
  try {
    name = new Intl.DisplayNames([code], { type: 'language' }).of(code) || code;
  } catch {
    // an unknown code: show it
  }
  return Array.from(name).slice(0, 2).join('').toLocaleUpperCase(code);
}

// number is n in the interface's language: "1,234".
export const number = (n) => Number(n).toLocaleString(locale());

export function initials(name) {
  const words = String(name).trim().split(/\s+/).filter(Boolean);
  if (!words.length) return '?';
  const first = Array.from(words[0])[0];
  const last = words.length > 1 ? Array.from(words.at(-1))[0] : '';
  return (first + last).toUpperCase();
}

// copyText puts text on the clipboard: the Clipboard API where the page may
// use it (HTTPS, localhost), else the older way through a selected
// textarea, which works on a plain-HTTP LAN address too.
export async function copyText(text) {
  if (globalThis.navigator?.clipboard && globalThis.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // fall through
    }
  }
  const area = document.createElement('textarea');
  area.value = text;
  area.setAttribute('readonly', '');
  area.style.position = 'fixed';
  area.style.opacity = '0';
  document.body.appendChild(area);
  area.select();
  let ok = false;
  try {
    ok = document.execCommand('copy');
  } finally {
    area.remove();
  }
  return ok;
}

// saveText downloads text as a file named name.
export function saveText(name, text) {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
