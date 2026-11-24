// Audio tracks in words. Pure, tested with `node --test`.
import { languageName } from './catalog.js';
import { t } from './i18n.js';

const layouts = { 1: 'audio.mono', 2: 'audio.stereo', 6: '5.1', 8: '7.1' };

// audioLabel is "English · 5.1 · Commentary".
export function audioLabel(a) {
  const layout = layouts[a.channels];
  return [a.language ? languageName(a.language) : t('lang.unknown'), layout ? t(layout) : t('audio.channels', { n: a.channels }), a.label]
    .filter(Boolean)
    .join(' · ');
}

// seasonOf is the season of an episode id like "tt0903747-s01e04".
export function seasonOf(videoId) {
  const m = /-s(\d+)e\d+$/.exec(videoId || '');
  return m ? Number(m[1]) : 0;
}
