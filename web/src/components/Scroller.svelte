<script>
  // A strip of cards that scrolls sideways without a scrollbar: arrows at
  // its edges page through it (shown on hover, only where there is more),
  // the mouse drags it, and touch, trackpads and Shift+wheel scroll it as
  // before. A drag does not open the card it started on. In a right to
  // left interface "next" is on the left.
  import { onMount } from 'svelte';
  import { t } from '../lib/i18n.js';

  // col and gap are the card width and spacing; colSmall and gapSmall the
  // same on a phone.
  let { children, col = 184, gap = 24, colSmall = 120, gapSmall = 12 } = $props();

  let track;
  let atStart = $state(true);
  let atEnd = $state(true);

  // RTL scrolls to negative scrollLeft; the distance from the start is the
  // same either way.
  function update() {
    if (!track) return;
    const from = Math.abs(track.scrollLeft);
    atStart = from < 8;
    atEnd = from + track.clientWidth >= track.scrollWidth - 8;
  }

  function page(dir) {
    const rtl = getComputedStyle(track).direction === 'rtl';
    track.scrollBy({ left: dir * (rtl ? -1 : 1) * track.clientWidth * 0.85, behavior: 'smooth' });
  }

  // Dragging with the mouse: past a few pixels it is a drag, not a click.
  let drag = null; // { x, left, moved }
  let dragging = $state(false);
  function down(e) {
    if (e.pointerType !== 'mouse' || e.button !== 0) return;
    drag = { x: e.clientX, left: track.scrollLeft, moved: false };
  }
  function move(e) {
    if (!drag) return;
    // The mouse moves in screen pixels, the track scrolls in its own: they
    // differ by the page's zoom (the profile's UI size).
    const dx = (e.clientX - drag.x) / (track.currentCSSZoom || 1);
    if (!drag.moved && Math.abs(dx) < 6) return;
    if (!drag.moved) {
      drag.moved = dragging = true;
      track.setPointerCapture(e.pointerId);
    }
    track.scrollLeft = drag.left - dx;
  }
  function up(e) {
    if (!drag) return;
    if (drag.moved) {
      track.releasePointerCapture?.(e.pointerId);
      // The click that ends a drag (it comes right after) is not a click
      // on a card.
      setTimeout(() => (dragging = false), 0);
    }
    drag = null;
  }

  onMount(() => {
    update();
    const ro = new ResizeObserver(update);
    ro.observe(track);
    for (const c of track.children) ro.observe(c);
    return () => ro.disconnect();
  });
</script>

<div class="scroller" style="--col: {col}px; --gap: {gap}px; --col-sm: {colSmall}px; --gap-sm: {gapSmall}px">
  <div class="track" class:dragging bind:this={track} onscroll={update}
    onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up}
    onclickcapture={(e) => { if (dragging) { e.preventDefault(); e.stopPropagation(); } }}
    ondragstart={(e) => e.preventDefault()} role="presentation">
    {@render children()}
  </div>
  {#if !atStart}
    <button class="arrow prev" aria-label={t('scroller.prev')} onclick={() => page(-1)} tabindex="-1">
      <svg class="flip-rtl" viewBox="0 0 24 24" width="28" height="28" aria-hidden="true"><path d="M15 5l-7 7 7 7" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" /></svg>
    </button>
  {/if}
  {#if !atEnd}
    <button class="arrow next" aria-label={t('scroller.next')} onclick={() => page(1)} tabindex="-1">
      <svg class="flip-rtl" viewBox="0 0 24 24" width="28" height="28" aria-hidden="true"><path d="M9 5l7 7-7 7" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" /></svg>
    </button>
  {/if}
</div>

<style>
  .scroller { position: relative; }
  .track {
    display: grid; grid-auto-flow: column; grid-auto-columns: var(--col); gap: var(--gap);
    overflow-x: auto; padding: 10px 8px 16px; margin: -4px -8px 0;
    scroll-snap-type: x proximity; scroll-padding-inline: 4px; scrollbar-width: none;
  }
  .track::-webkit-scrollbar { display: none; }
  .track.dragging { scroll-snap-type: none; cursor: grabbing; user-select: none; }
  .track.dragging :global(*) { pointer-events: none; }
  .track > :global(*) { scroll-snap-align: start; }
  .arrow {
    position: absolute; top: 6px; bottom: 16px; width: 64px; z-index: 2;
    display: flex; align-items: center; justify-content: center;
    border: 0; padding: 0; color: var(--text); opacity: 0; transition: opacity var(--dur) var(--ease);
  }
  .prev { inset-inline-start: -4px; background: linear-gradient(to right, var(--bg) 20%, transparent); }
  .next { inset-inline-end: -4px; background: linear-gradient(to left, var(--bg) 20%, transparent); }
  :global([dir='rtl']) .prev { background: linear-gradient(to left, var(--bg) 20%, transparent); }
  :global([dir='rtl']) .next { background: linear-gradient(to right, var(--bg) 20%, transparent); }
  .arrow svg {
    border-radius: 50%; background: color-mix(in srgb, var(--bg) 75%, transparent); border: 1px solid var(--border);
    padding: 10px; width: 48px; height: 48px; box-sizing: border-box; box-shadow: 0 6px 20px rgba(0, 0, 0, 0.4);
    transition: background var(--dur) var(--ease), color var(--dur) var(--ease), transform var(--dur-fast) var(--ease);
  }
  .scroller:hover .arrow, .arrow:focus-visible { opacity: 1; }
  .arrow:hover svg { background: var(--surface-2); color: var(--accent); transform: scale(1.08); }
  .arrow:active svg { transform: scale(0.94); }
  /* Touch screens swipe; arrows only get in the way there. */
  @media (hover: none) {
    .arrow { display: none; }
  }
  @media (max-width: 720px) {
    .track { grid-auto-columns: var(--col-sm); gap: var(--gap-sm); }
  }
</style>
