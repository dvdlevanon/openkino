// The colour themes: accent, surfaces and background, one per profile
// colour (the colours ProfileEditor offers). app.css draws each under
// :root[data-theme=…]; the server keeps the same ids (api.Themes). Then
// the UI sizes.

export const themes = [
  { id: 'cinema', color: '#F2B33D' },
  { id: 'night', color: '#7FB7E8' },
  { id: 'forest', color: '#9ED3A4' },
  { id: 'sunset', color: '#E89A7F' },
  { id: 'dusk', color: '#C7B8F0' },
  { id: 'sunny', color: '#E8D27F' },
  { id: 'candy', color: '#F28DB2' },
  { id: 'plain', color: '#808080' },
];

export const defaultTheme = 'cinema';

const ids = new Set(themes.map((t) => t.id));

// themeOf is the theme a profile sees: its own choice, else its colour's,
// else the default.
export function themeOf(profile) {
  if (ids.has(profile?.theme)) return profile.theme;
  const c = (profile?.color || '').toUpperCase();
  return themes.find((t) => t.color === c)?.id ?? defaultTheme;
}

// The UI's zoom, in percent (text, icons, spacing, posters alike): app.css
// zooms the page by --zoom, set from it. The server keeps the same bounds
// (state.ZoomMin, state.ZoomMax).
export const zoomMin = 30;
export const zoomMax = 400;
export const zoomStep = 10;
export const zoomPresets = [80, 90, 100, 125, 150];

// zoomOf is the zoom a profile sees: its own, else 100.
export function zoomOf(profile) {
  const z = profile?.ui_zoom;
  return Number.isInteger(z) && z >= zoomMin && z <= zoomMax ? z : 100;
}

// zoomBy is the zoom one step bigger (dir 1) or smaller (-1) than z: the
// next multiple of the step, within the bounds.
export function zoomBy(z, dir) {
  const next = dir > 0 ? Math.floor(z / zoomStep) * zoomStep + zoomStep : Math.ceil(z / zoomStep) * zoomStep - zoomStep;
  return Math.max(zoomMin, Math.min(zoomMax, next));
}
