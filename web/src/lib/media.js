// Audio tracks in words. Pure, tested with `node --test`.
import { languageName } from './catalog.js';

const layouts = { 1: 'Mono', 2: 'Stereo', 6: '5.1', 8: '7.1' };

// audioLabel is "English · 5.1 · Commentary".
export function audioLabel(a) {
  return [a.language ? languageName(a.language) : 'Unknown language', layouts[a.channels] || `${a.channels} channels`, a.label]
    .filter(Boolean)
    .join(' · ');
}

// seasonOf is the season of an episode id like "tt0903747-s01e04".
export function seasonOf(videoId) {
  const m = /-s(\d+)e\d+$/.exec(videoId || '');
  return m ? Number(m[1]) : 0;
}
