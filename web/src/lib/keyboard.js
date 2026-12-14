// The on-screen keyboard's layouts and its edits to a field's text. Pure
// (no Svelte, no DOM), tested with `node --test`.

// layouts: one per language, keyed by its ISO 639-1 code, each a list of
// rows of keys as a physical keyboard of that language has them (always
// left to right, as the keys sit). shift: the layout has capitals.
// Adding a language is one more entry here.
export const layouts = {
  en: {
    shift: true,
    rows: [
      ['1', '2', '3', '4', '5', '6', '7', '8', '9', '0'],
      ['q', 'w', 'e', 'r', 't', 'y', 'u', 'i', 'o', 'p'],
      ['a', 's', 'd', 'f', 'g', 'h', 'j', 'k', 'l', "'"],
      ['z', 'x', 'c', 'v', 'b', 'n', 'm', ',', '.', '-'],
    ],
  },
  he: {
    shift: false,
    rows: [
      ['1', '2', '3', '4', '5', '6', '7', '8', '9', '0'],
      ['/', "'", 'ק', 'ר', 'א', 'ט', 'ו', 'ן', 'ם', 'פ'],
      ['ש', 'ד', 'ג', 'כ', 'ע', 'י', 'ח', 'ל', 'ך', 'ף'],
      ['ז', 'ס', 'ב', 'ה', 'נ', 'מ', 'צ', 'ת', 'ץ', '.'],
    ],
  },
};

// numpad is the layout for number fields (a year).
export const numpad = [
  ['1', '2', '3'],
  ['4', '5', '6'],
  ['7', '8', '9'],
  ['0'],
];

// choices are the layouts the keyboard offers, the interface's language
// first, then the config's interface and metadata languages that have
// one; English when none has.
export function choices(ui, offered = []) {
  const out = [];
  for (const l of [ui, ...offered]) if (layouts[l] && !out.includes(l)) out.push(l);
  return out.length ? out : ['en'];
}

// next is the layout after now among list (the globe key), round.
export function next(list, now) {
  return list[(list.indexOf(now) + 1) % list.length];
}

// put types text over value's selection [start, end): the new value and
// where the caret goes. max (> 0) is the field's maxlength: text that
// would pass it is not typed.
export function put(value, start, end, text, max = 0) {
  const v = value.slice(0, start) + text + value.slice(end);
  if (max > 0 && Array.from(v).length > max) return { value, caret: end };
  return { value: v, caret: start + text.length };
}

// erase deletes value's selection [start, end), or the character before
// the caret when nothing is selected (a whole one, even outside the BMP).
export function erase(value, start, end) {
  if (start !== end) return { value: value.slice(0, start) + value.slice(end), caret: start };
  if (start === 0) return { value, caret: 0 };
  const lo = value.charCodeAt(start - 1);
  const n = start >= 2 && lo >= 0xdc00 && lo <= 0xdfff ? 2 : 1;
  return { value: value.slice(0, start - n) + value.slice(start), caret: start - n };
}

// keep keeps a box of w×h whose top left corner is (x, y) inside a
// viewport of vw×vh: the corner it can be at.
export function keep(x, y, w, h, vw, vh) {
  return { x: Math.max(0, Math.min(x, vw - w)), y: Math.max(0, Math.min(y, vh - h)) };
}
