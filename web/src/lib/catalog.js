// Lookups the screens share, fetched once per page load.
import { api } from './api.js';

let genres;

// genreIds maps genre names (as titles list them) to their ids.
export function genreIds() {
  genres ??= api.get('/api/genres').then((list) => new Map(list.map((g) => [g.name, g.id]))).catch((err) => {
    genres = undefined;
    throw err;
  });
  return genres;
}

const names = typeof Intl !== 'undefined' && Intl.DisplayNames ? new Intl.DisplayNames(['en'], { type: 'language' }) : null;

// languageName is "Hebrew" for "he".
export function languageName(code) {
  if (!code) return 'Unknown';
  try {
    return names?.of(code) || code;
  } catch {
    return code;
  }
}

// rtl languages are written right to left.
const rtl = new Set(['he', 'ar', 'fa', 'ur', 'yi', 'ps', 'sd', 'ug', 'dv']);
export const isRTL = (code) => rtl.has(code);

// sourceName says where a subtitle came from.
export function sourceName(source) {
  return { embedded: 'from the file', loose: 'came with the file', opensubtitles: 'OpenSubtitles' }[source] || source;
}
