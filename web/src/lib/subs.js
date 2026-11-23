// Which subtitle to show. Pure functions over the API's video view,
// tested with `node --test`.

// languages of a video's subtitles: the configured default first.
export function languages(video) {
  const out = [];
  if (video.subtitles.some((s) => s.language === video.default_subtitle_language)) out.push(video.default_subtitle_language);
  for (const s of video.subtitles) if (!out.includes(s.language)) out.push(s.language);
  return out;
}

// candidates in a language, best score first.
export function candidates(video, language) {
  return video.subtitles.filter((s) => s.language === language).sort((a, b) => b.score - a.score);
}

// chosen is the subtitle to show in a language: the chosen one when it is
// this video's (a series default may name another episode's file), else
// the best scored.
export function chosen(video, language) {
  const list = candidates(video, language);
  const c = video.subtitle_choice.find((x) => x.language === language);
  return list.find((s) => s.file === c?.file) || list[0] || null;
}

// isConfirmed: someone picked this file for this video (or its series).
export function isConfirmed(video, file) {
  return video.subtitle_choice.some((c) => c.file === file && c.confirmed);
}

// pickLanguage is the language to show: the wanted one when the video has
// it, "off" when that was asked for, else the first it has.
export function pickLanguage(video, wanted) {
  if (wanted === 'off') return 'off';
  const langs = languages(video);
  if (langs.includes(wanted)) return wanted;
  return langs[0] || 'off';
}
