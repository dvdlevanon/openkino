// The colour themes: accent, surfaces and background, one per profile
// colour (the colours ProfileEditor offers). app.css draws each under
// :root[data-theme=…]; the server keeps the same ids (api.Themes).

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
