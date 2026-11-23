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
// milliseconds and lines of runs.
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
    cues.push({ start, end, lines: body.map(line) });
  }
  return cues.sort((a, b) => a.start - b.start);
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
