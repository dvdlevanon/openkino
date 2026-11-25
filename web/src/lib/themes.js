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

// The sizes the whole UI can be drawn at (text, icons, spacing, posters):
// app.css zooms the page by --zoom under :root[data-size=…]. The server
// keeps the same ids (api.UISizes).
export const sizes = [
  { id: 'small' },
  { id: 'normal' },
  { id: 'large' },
];

const sizeIds = new Set(sizes.map((s) => s.id));

// sizeOf is the size a profile sees: its own choice, else normal.
export function sizeOf(profile) {
  return sizeIds.has(profile?.ui_size) ? profile.ui_size : 'normal';
}
