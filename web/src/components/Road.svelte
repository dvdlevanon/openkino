<script>
  // A journey as a road: it winds down the page from Start to Finish, each
  // title a checkpoint on it with its card beside. Watched checkpoints get
  // a check and the road behind the last one is painted in; the next one
  // pulses. On a wide screen the road swings left and right with the cards
  // on the open side; on a narrow one it keeps to the start edge.
  import Poster from './Poster.svelte';
  import { links } from '../lib/paths.js';
  import { t } from '../lib/i18n.js';

  let { steps = [], finished = false } = $props();

  let width = $state(0);
  const W = $derived(width || 1000);
  const wide = $derived(W >= 720);
  const rowH = $derived(wide ? 200 : 150);
  const top = 70;
  const bottom = 110;
  const H = $derived(top + steps.length * rowH + bottom);
  const rtl = $derived(typeof document !== 'undefined' && document.documentElement.dir === 'rtl');

  // x from the start edge; flipped for right to left.
  function at(x) {
    return rtl ? W - x : x;
  }
  // On a wide screen the road swings between two lanes, closer in on a
  // smaller screen so the cards outside them have room.
  const lane = $derived(W >= 1100 ? 0.32 : 0.4);
  const nodes = $derived(steps.map((s, i) => {
    const x = wide ? (i % 2 === 0 ? W * lane : W * (1 - lane)) : (i % 2 === 0 ? 30 : 58);
    return { x, y: top + i * rowH + rowH / 2, s, i, right: wide && i % 2 === 1 };
  }));
  // A card sits outside its checkpoint, so the road's swings stay clear
  // (on a narrow screen, after the road), mirrored for right to left.
  function cardStyle(n) {
    const [s, e] = rtl ? ['right', 'left'] : ['left', 'right'];
    if (!wide) return `${s}: 96px; ${e}: 0; top: ${n.y}px`;
    const room = (n.right ? W - n.x : n.x) - 44;
    const side = n.right ? `${s}: ${n.x + 44}px` : `${e}: ${W - n.x + 44}px`;
    return `${side}; top: ${n.y}px; width: ${Math.min(460, room)}px`;
  }
  const start = $derived({ x: wide ? W * 0.5 : 44, y: 24 });
  const end = $derived({ x: wide ? W * 0.5 : 44, y: H - 50 });

  function curve(pts) {
    let d = `M ${at(pts[0].x)} ${pts[0].y}`;
    for (let k = 1; k < pts.length; k++) {
      const a = pts[k - 1];
      const b = pts[k];
      const h = (b.y - a.y) * 0.55;
      d += ` C ${at(a.x)} ${a.y + h}, ${at(b.x)} ${b.y - h}, ${at(b.x)} ${b.y}`;
    }
    return d;
  }
  const road = $derived(curve([start, ...nodes, end]));
  // Travelled: from Start to the last title seen (to Finish when done).
  const last = $derived(steps.reduce((m, s, i) => (s.seen ? i : m), -1));
  const travelled = $derived(finished ? road : last >= 0 ? curve([start, ...nodes.slice(0, last + 1)]) : '');
</script>

<div class="road steps" class:wide bind:clientWidth={width} style="height: {H}px" data-road>
  <svg width={W} height={H} viewBox="0 0 {W} {H}" aria-hidden="true">
    <path class="base" d={road} />
    <path class="lane" d={road} />
    {#if travelled}<path class="done" d={travelled} pathLength="1" />{/if}
  </svg>

  <span class="end start" style="left: {at(start.x)}px; top: {start.y}px">
    <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M5 21V4h11l-1.5 4L16 12H7v9z"></path></svg>
    <b>{t('journeys.road-start')}</b>
  </span>
  <span class="end finish" class:won={finished} style="left: {at(end.x)}px; top: {end.y}px" data-finish={finished || undefined}>
    <span class="flag" aria-hidden="true"></span>
    <b>{t('journeys.road-finish')}</b>
  </span>

  <ol>
    {#each nodes as n (n.s.title.id)}
      <li class:seen={n.s.seen} class:next={n.s.next} data-step={n.s.title.id}>
        <span class="node" style="left: {at(n.x)}px; top: {n.y}px">
          {#if n.s.seen}
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round" aria-label={t('journeys.seen')}><path d="M5 12.5l4.5 4.5L19 7.5"></path></svg>
          {:else}{n.i + 1}{/if}
        </span>
        <div class="card" style={cardStyle(n)}>
          <a class="poster" href={links.title(n.s.title.id)}><Poster title={n.s.title} sizes="80px" /></a>
          <div class="what">
            <a class="name" href={links.title(n.s.title.id)} dir="auto">{n.s.title.title}</a>
            <span class="sub">{n.s.title.year || ''}</span>
            <span class="marks">
              {#if n.s.next}<span class="mark up">{t('journeys.up-next')}</span>{/if}
              {#if n.s.seen}<span class="mark">✓ {t('journeys.seen')}</span>{:else if n.s.watched_before}<span class="mark dim">{t('journeys.before')}</span>{/if}
            </span>
          </div>
          <a class="play" href={links.play(n.s.title)} aria-label={t('play') + ': ' + n.s.title.title}>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>
          </a>
        </div>
      </li>
    {/each}
  </ol>
</div>

<style>
  .road { position: relative; margin-top: 28px; }
  .road > svg { position: absolute; inset: 0; overflow: visible; }
  .road > svg path { fill: none; stroke-linecap: round; stroke-linejoin: round; }
  .base { stroke: color-mix(in srgb, var(--text) 13%, transparent); stroke-width: 30; }
  .lane { stroke: color-mix(in srgb, var(--text) 40%, transparent); stroke-width: 2.5; stroke-dasharray: 12 14; }
  .done {
    stroke: var(--accent); stroke-width: 9; stroke-dasharray: 1; stroke-dashoffset: 0;
    filter: drop-shadow(0 0 6px color-mix(in srgb, var(--accent) 60%, transparent));
    animation: drive 1.6s ease-out both;
  }
  @keyframes drive { from { stroke-dashoffset: 1; } to { stroke-dashoffset: 0; } }

  ol { list-style: none; margin: 0; padding: 0; }
  .node {
    position: absolute; transform: translate(-50%, -50%); width: 44px; height: 44px; border-radius: 50%;
    display: flex; align-items: center; justify-content: center; z-index: 1;
    font-weight: 700; font-size: 16px; color: var(--text);
    background: var(--surface-2); border: 3px solid color-mix(in srgb, var(--text) 35%, transparent);
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.45);
  }
  .seen .node { background: var(--accent); border-color: var(--accent); color: var(--on-accent); }
  .next .node {
    width: 54px; height: 54px; font-size: 19px; background: var(--bg); border: 4px solid var(--accent); color: var(--accent);
    animation: pulse 1.8s ease-out infinite;
  }
  @keyframes pulse {
    0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--accent) 55%, transparent); }
    100% { box-shadow: 0 0 0 18px transparent; }
  }

  .card {
    position: absolute; transform: translateY(-50%); display: grid; grid-template-columns: 80px 1fr 48px;
    align-items: center; gap: 14px; padding: 10px 12px; border-radius: 14px;
    background: var(--surface); border: 1px solid var(--border); box-shadow: 0 8px 24px -12px rgba(0, 0, 0, 0.6);
  }
  .next .card { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent), 0 10px 28px -12px rgba(0, 0, 0, 0.7); }
  .seen .card { opacity: 0.8; }
  .poster { display: block; }
  .what { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .name { font-size: 17px; font-weight: 700; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .name:hover { color: var(--accent); }
  .sub { font-size: 13px; color: var(--muted); }
  .marks { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 4px; }
  .mark { font-size: 12px; font-weight: 600; color: var(--accent); }
  .mark.up { background: var(--accent); color: var(--on-accent); padding: 1px 8px; border-radius: 999px; }
  .mark.dim { color: var(--muted); font-weight: 500; }
  .play {
    display: inline-flex; width: 48px; height: 48px; border-radius: 50%; align-items: center; justify-content: center;
    background: var(--surface-2); color: var(--text);
  }
  .play:hover, .next .play { background: var(--accent); color: var(--on-accent); }

  .end {
    position: absolute; transform: translate(-50%, -50%); z-index: 1; display: flex; align-items: center; gap: 6px;
    padding: 6px 14px; border-radius: 999px; font-size: 14px; white-space: nowrap;
    background: var(--surface-2); border: 1px solid var(--border); box-shadow: 0 4px 12px rgba(0, 0, 0, 0.4);
  }
  .start svg { color: var(--accent); }
  .flag {
    width: 18px; height: 14px; border-radius: 2px;
    background: repeating-conic-gradient(var(--text) 0 25%, var(--surface) 0 50%) 0 0 / 9px 7px;
  }
  .finish.won { background: linear-gradient(135deg, #8a6a2c, #f0d896 40%, #b8913e); color: #2a1606; border-color: #f0d896; box-shadow: 0 0 18px rgba(240, 200, 90, 0.7); }
  .finish.won .flag { background: repeating-conic-gradient(#2a1606 0 25%, #f6ead6 0 50%) 0 0 / 9px 7px; }

  @media (max-width: 720px) {
    .card { grid-template-columns: 56px 1fr 44px; gap: 10px; padding: 8px 10px; }
    .name { font-size: 15px; }
    .play { width: 44px; height: 44px; }
    .node { width: 38px; height: 38px; font-size: 14px; }
    .next .node { width: 46px; height: 46px; }
  }
  @media (prefers-reduced-motion: reduce) {
    .done, .next .node { animation: none; }
  }
</style>
