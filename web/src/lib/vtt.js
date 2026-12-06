// WebVTT, parsed for openkino's own subtitle renderer. Pure, tested with
// `node --test`.

const timing = /^\s*((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})\s+-->\s+((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})/;

// ms reads "01:02:03.456" or "02:03.456" as milliseconds.
export function ms(stamp) {
  const [clock, frac] = stamp.split(/[.,]/);
  const parts = clock.split(':').map(Number);
  while (parts.length < 3) parts.unshift(0);
  const [h, m, s] = parts;
  return ((h * 60 + m) * 60 + s) * 1000 + Number(frac.padEnd(3, '0').slice(0, 3));
}

const entities = { amp: '&', lt: '<', gt: '>', nbsp: ' ', lrm: '‎', rlm: '‏', quot: '"', apos: "'" };
const decode = (s) =>
  s.replace(/&(#x?[0-9a-f]+|[a-z]+);/gi, (all, e) => {
    if (e[0] === '#') {
      const n = e[1] === 'x' || e[1] === 'X' ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10);
      return Number.isFinite(n) ? String.fromCodePoint(n) : all;
    }
    return entities[e.toLowerCase()] ?? all;
  });

// line splits one line of cue text into runs of plain, italic, bold and
// underlined text. Other tags (voices, classes, timestamps) are dropped.
export function line(text) {
  const runs = [];
  const on = { i: false, b: false, u: false };
  for (const part of text.split(/(<[^>]*>)/)) {
    if (!part) continue;
    const tag = /^<(\/?)([a-z]+)[^>]*>$/i.exec(part);
    if (tag) {
      const name = tag[2].toLowerCase();
      if (name in on) on[name] = tag[1] !== '/';
      continue;
    }
    if (part.startsWith('<')) continue; // a timestamp tag
    const run = { text: decode(part), i: on.i, b: on.b, u: on.u };
    const last = runs.at(-1);
    if (last && last.i === run.i && last.b === run.b && last.u === run.u) last.text += run.text;
    else runs.push(run);
  }
  return runs;
}

// parse returns the cues of a WebVTT file in start order: {start, end} in
// milliseconds and lines, each {runs, rtl}: its text runs and whether most of
// its letters are right-to-left.
export function parse(text) {
  const cues = [];
  const blocks = text.replace(/^﻿/, '').replace(/\r\n?/g, '\n').split(/\n[ \t]*\n/);
  for (const block of blocks) {
    const lines = block.split('\n');
    const at = lines.findIndex((l) => l.includes('-->'));
    if (at < 0 || /^(NOTE|STYLE|REGION)\b/.test(lines[0])) continue;
    const m = timing.exec(lines[at]);
    if (!m) continue;
    const start = ms(m[1]);
    const end = ms(m[2]);
    const body = lines.slice(at + 1).filter((l) => l.trim() !== '');
    if (end <= start || !body.length) continue;
    cues.push({ start, end, text: body });
  }
  const fix = reversed(cues);
  for (const c of cues) {
    c.lines = c.text.map((l) => {
      const runs = line(fix && isRTL(visible(l)) ? swapEdges(l) : l);
      return { runs, rtl: isRTL(runs.map((r) => r.text).join('')) };
    });
    delete c.text;
  }
  return cues.sort((a, b) => a.start - b.start);
}

// Many right-to-left subtitle files (Hebrew, Arabic) are written for
// players that lay every line out left to right: their closing punctuation
// comes first and their dialogue dash last ("?מה קרה" for "מה קרה?").
// The converter fixes them (subconv.FixRTL); files converted before it are
// fixed here, the same way.
const sentenceEnd = /[.,!?:…]/;
const edge = /^[.,!?:…\-–— ]$/;
const rtlLetter = /[\p{Script=Hebrew}\p{Script=Arabic}\p{Script=Syriac}\p{Script=Thaana}\p{Script=Nko}]/u;

// isRTL tells whether most of a line's letters are right-to-left ones.
export function isRTL(text) {
  let rtl = 0;
  let ltr = 0;
  for (const ch of text) {
    if (!/\p{L}/u.test(ch)) continue;
    if (rtlLetter.test(ch)) rtl++;
    else ltr++;
  }
  return rtl > ltr;
}

const visible = (l) => decode(l.replace(/<[^>]*>/g, '')).trim();

// reversed tells whether a file's right-to-left lines were written for a
// left-to-right player: more of them start with a sentence's closing
// punctuation than end with it.
export function reversed(cues) {
  let starts = 0;
  let ends = 0;
  for (const c of cues) {
    for (const l of c.text) {
      const v = [...visible(l)];
      if (!v.length || !isRTL(v.join(''))) continue;
      const first = sentenceEnd.test(v[0]);
      const last = sentenceEnd.test(v.at(-1));
      if (first && !last) starts++;
      else if (last && !first) ends++;
    }
  }
  return starts > ends;
}

// swapEdges moves a line's leading punctuation to its end and its trailing
// punctuation to its start, each run reversed so it reads the same way.
// Opening tags at the start and closing tags at the end stay in place.
export function swapEdges(l) {
  const [, open, body, close] = /^((?:<[ibu]>)*)(.*?)((?:<\/[ibu]>)*)$/.exec(l);
  const r = [...body];
  let a = 0;
  while (a < r.length && edge.test(r[a])) a++;
  if (a === r.length) return l; // punctuation only
  let b = r.length;
  while (b > a && edge.test(r[b - 1])) b--;
  const lead = r.slice(0, a).reverse().join('');
  const trail = r.slice(b).reverse().join('');
  return open + (trail + r.slice(a, b).join('') + lead).trim() + close;
}

// active returns the cues showing at time t (milliseconds), cues being in
// start order.
export function active(cues, t) {
  // The first cue that starts after t; every showing cue is before it.
  let lo = 0;
  let hi = cues.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (cues[mid].start <= t) lo = mid + 1;
    else hi = mid;
  }
  const out = [];
  // Cues are short: look back a little for ones still showing.
  for (let i = lo - 1; i >= 0 && i >= lo - 20; i--) {
    if (cues[i].end > t) out.unshift(cues[i]);
  }
  return out;
}
