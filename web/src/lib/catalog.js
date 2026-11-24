// Lookups the screens share, fetched once per page load.
import { api } from './api.js';
import { t, locale, isRTL as rtlLang } from './i18n.js';

let genres;

// genreIds maps genre names (as titles list them) to their ids.
export function genreIds() {
  genres ??= api.get('/api/genres').then((list) => new Map(list.map((g) => [g.name, g.id]))).catch((err) => {
    genres = undefined;
    throw err;
  });
  return genres;
}

const names = {};

// languageName is "Hebrew" for "he", in the interface's language ("עברית").
export function languageName(code) {
  if (!code) return t('lang.unknown-short');
  try {
    const l = locale();
    names[l] ??= typeof Intl !== 'undefined' && Intl.DisplayNames ? new Intl.DisplayNames([l], { type: 'language' }) : null;
    return names[l]?.of(code) || code;
  } catch {
    return code;
  }
}

// nativeName is a language named in itself: "עברית" for "he", "English"
// for "en", whatever the interface's language.
export function nativeName(code) {
  try {
    const n = new Intl.DisplayNames([code], { type: 'language' }).of(code) || code;
    return n.charAt(0).toLocaleUpperCase(code) + n.slice(1);
  } catch {
    return code;
  }
}

// isRTL: the language is written right to left.
export const isRTL = rtlLang;

// sourceName says where a subtitle came from.
export function sourceName(source) {
  const key = { embedded: 'source.embedded', loose: 'source.loose', opensubtitles: 'source.opensubtitles' }[source];
  return key ? t(key) : source;
}
