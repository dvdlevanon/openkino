// The interface's language: t() words a message in it. Messages live in
// messages/<lang>.js, one object per language with the same keys; a value
// is a string, or a function of the message's arguments (for numbers,
// plurals and names). A key missing in a language falls back to English.
// Pure (no Svelte), tested with `node --test`; the app re-renders its pages
// when the language changes (App.svelte keys them on it).
import en from './messages/en.js';
import he from './messages/he.js';

export const catalogs = { en, he };

// rtl languages are written right to left.
const rtl = new Set(['he', 'ar', 'fa', 'ur', 'yi', 'ps', 'sd', 'ug', 'dv']);
export const isRTL = (code) => rtl.has(code);

let current = 'en';

// locale is the interface's language now.
export const locale = () => current;

// dir is "rtl" or "ltr" for the interface's language.
export const dir = () => (isRTL(current) ? 'rtl' : 'ltr');

// setLocale changes the interface's language (unknown ones are English),
// and the page's lang and dir with it.
export function setLocale(code) {
  current = catalogs[code] ? code : 'en';
  if (typeof document !== 'undefined') {
    document.documentElement.lang = current;
    document.documentElement.dir = dir();
  }
  return current;
}

// t is a message in the interface's language: t('nav.home'),
// t('browse.count', { n: 3 }).
export function t(key, args = {}) {
  const m = catalogs[current]?.[key] ?? en[key];
  if (m === undefined) return key;
  return typeof m === 'function' ? m(args) : m;
}

// has reports whether a message exists (in English, so in every language).
export const has = (key) => key in en;
