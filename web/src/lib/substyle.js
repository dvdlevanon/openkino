// A profile's subtitle style as CSS. Pure, tested with `node --test`.

// The base size is 5% of the player's height; size_percent scales it. The
// page's zoom (the profile's UI size) is taken out: subtitles have their
// own size.
export function fontSize(style) {
  return `calc(5vh * ${(style.size_percent || 100) / 100} / var(--zoom, 1))`;
}

// shadow draws an outline of px pixels around the text, in eight
// directions plus a soft shadow, so it works in every browser.
export function shadow(px) {
  if (!px) return '0 1px 3px rgba(0, 0, 0, 0.8)';
  const out = [];
  for (const [x, y] of [[1, 0], [-1, 0], [0, 1], [0, -1], [1, 1], [-1, -1], [1, -1], [-1, 1]]) {
    out.push(`${x * px}px ${y * px}px 0 #000`);
  }
  out.push(`0 0 ${px + 2}px rgba(0, 0, 0, 0.8)`);
  return out.join(', ');
}

// fonts: label is a message key.
export const fonts = [
  { value: 'sans-serif', label: 'font.sans' },
  { value: 'serif', label: 'font.serif' },
  { value: 'monospace', label: 'font.monospace' },
];

export const colors = ['#ffffff', '#ffe14d', '#a8e6ff', '#b4f0b4'];
