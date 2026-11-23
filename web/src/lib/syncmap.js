// The subtitle sync map, as internal/syncmap applies it on the server:
// anchors in the subtitle's own timeline (milliseconds), each an offset to
// add there. Before the first anchor its offset applies; after the last,
// the last one's. Between two anchors the first one's mode decides:
// "hold" keeps its offset (a jump), "slide" moves linearly to the next
// anchor's (drift). Pure, tested with `node --test`.

export const HOLD = 'hold';
export const SLIDE = 'slide';

// offset at subtitle time t.
export function offset(anchors, t) {
  const n = anchors.length;
  if (n === 0) return 0;
  if (t <= anchors[0].at_ms) return anchors[0].offset_ms;
  if (t >= anchors[n - 1].at_ms) return anchors[n - 1].offset_ms;
  let k = 1;
  while (anchors[k].at_ms <= t) k++;
  const a = anchors[k - 1];
  const b = anchors[k];
  if (a.mode !== SLIDE) return a.offset_ms;
  const frac = (t - a.at_ms) / (b.at_ms - a.at_ms);
  return Math.round(a.offset_ms + frac * (b.offset_ms - a.offset_ms));
}

// apply shifts cues by the map: each end by the offset at that time. A cue
// that crosses a backward jump keeps its length; cues ending before 0 are
// dropped, ones starting before 0 start at 0; the result is in start order.
export function apply(anchors, cues) {
  const out = [];
  for (const c of cues) {
    let start = c.start + offset(anchors, c.start);
    let end = c.end + offset(anchors, c.end);
    if (end <= start) end = start + (c.end - c.start);
    if (end <= 0) continue;
    start = Math.max(start, 0);
    out.push({ ...c, start, end });
  }
  return out.sort((a, b) => a.start - b.start);
}

// subtitleTime is the subtitle time shown at video time v: the s with
// s + offset(s) = v, found by a few rounds of fixed-point steps.
export function subtitleTime(anchors, v) {
  let s = v;
  for (let i = 0; i < 8; i++) {
    const next = Math.max(0, v - offset(anchors, s));
    if (Math.abs(next - s) < 1) return Math.round(next);
    s = next;
  }
  return Math.round(s);
}

// near is how close (in subtitle time) a nudge must be to an anchor to
// change it rather than add one.
export const NEAR_MS = 10000;

// nudge moves the subtitles shown at video time v by delta milliseconds:
// the anchor near there changes, or a new one is added (holding, so what
// was already in sync before it stays so). Returns a new map.
export function nudge(anchors, v, delta) {
  const s = subtitleTime(anchors, v);
  const list = anchors.map((a) => ({ ...a }));
  let best = -1;
  for (let i = 0; i < list.length; i++) {
    if (Math.abs(list[i].at_ms - s) <= NEAR_MS && (best < 0 || Math.abs(list[i].at_ms - s) < Math.abs(list[best].at_ms - s))) best = i;
  }
  if (best >= 0) {
    list[best].offset_ms += delta;
    return list;
  }
  list.push({ at_ms: s, offset_ms: offset(anchors, s) + delta, mode: HOLD });
  return list.sort((a, b) => a.at_ms - b.at_ms);
}
