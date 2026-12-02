<script>
  import { src } from '../lib/format.js';
  // A list shelf's cover: a mosaic of its posters (the server spreads them
  // over the whole list), a glimpse of all it holds, with the list's sign
  // in a corner. A list is not any one of its films: with too few posters
  // for a mosaic, its sign and name over a dark blur of them instead (a
  // lone poster read as that film's shelf).
  let { list = '', label = '', posters = [] } = $props();

  // family is the sign a list wears: its award, its collection, or how
  // it was made from ratings.
  const family = $derived.by(() => {
    if (list.startsWith('oscar-')) return 'oscar';
    if (list === 'palme-dor') return 'palm';
    if (list === 'golden-lion' || list === 'golden-bear') return 'laurel';
    if (list === 'criterion') return 'disc';
    if (list === 'film-registry') return 'columns';
    if (list === 'decade') return 'hourglass';
    if (list === 'genre') return 'clapper';
    return 'star';
  });
  const award = $derived(['oscar', 'palm', 'laurel'].includes(family));
  const back = $derived(posters.slice(0, 4));
  // The mosaic: 3 × 3 posters (2 × 2 with fewer), each 2:3 like the cover.
  const mosaic = $derived(posters.length >= 9 ? posters.slice(0, 9) : posters.length >= 4 ? posters.slice(0, 4) : []);
</script>

{#snippet sign(cls)}
  <svg class={cls} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
    {#if family === 'oscar'}
      <circle cx="12" cy="4" r="1.8"></circle><path d="M10.2 7h3.6l-.6 7h-2.4zM11 14v4M13 14v4M9 18h6M7.5 21h9"></path>
    {:else if family === 'palm'}
      <path d="M12 21V11M12 11C9.5 6.5 5.5 6 3 8M12 11c2.5-4.5 6.5-5 9-3M12 11C11 7 8.5 4 5 4M12 11c1-4 3.5-7 7-7M9 21h6"></path>
    {:else if family === 'laurel'}
      <path d="M12 20c-4.2-1-7-5-7-10.5M12 20c4.2-1 7-5 7-10.5M5.3 8.5c1.2-.8 2.4-.6 3.2.4M5.6 12.5c1.3-.7 2.6-.4 3.4.8M6.8 16.2c1.3-.4 2.5 0 3.1 1.1M18.7 8.5c-1.2-.8-2.4-.6-3.2.4M18.4 12.5c-1.3-.7-2.6-.4-3.4.8M17.2 16.2c-1.3-.4-2.5 0-3.1 1.1"></path>
    {:else if family === 'disc'}
      <circle cx="12" cy="12" r="9"></circle><circle cx="12" cy="12" r="2.5"></circle><path d="M12 3a9 9 0 0 1 9 9"></path>
    {:else if family === 'columns'}
      <path d="M3 9l9-5 9 5zM5.5 9v9M10 9v9M14 9v9M18.5 9v9M4 18h16M3 21h18"></path>
    {:else if family === 'hourglass'}
      <path d="M6 3h12M6 21h12M7 3v3l5 6 5-6V3M7 21v-3l5-6 5 6v3"></path>
    {:else if family === 'clapper'}
      <rect x="3" y="10" width="18" height="11" rx="1.5"></rect><path d="M3 10l1.3-5.3L20 2.8l1 4.6zM8.3 4l2.4 4.6M13.7 3.3l2.4 4.6"></path>
    {:else}
      <path d="M12 3l2.6 5.6 6.1.7-4.5 4.2 1.2 6L12 16.6l-5.4 2.9 1.2-6-4.5-4.2 6.1-.7z"></path>
    {/if}
  </svg>
{/snippet}

{#if mosaic.length}
  <div class="cover mosaic" class:award class:nine={mosaic.length === 9} data-cover={family} data-mosaic={mosaic.length} aria-hidden="true">
    {#each mosaic as p, i (i)}<img src={src(p, 200)} alt="" loading="lazy" />{/each}
    <span class="badge">{@render sign('mini')}</span>
  </div>
{:else}
<div class="cover" class:award data-cover={family} aria-hidden="true">
  {#if back.length}
    <div class="back" class:one={back.length === 1}>
      {#each back as p, i (i)}<img src={src(p, 200)} alt="" loading="lazy" />{/each}
    </div>
  {/if}
  <div class="face">
    {@render sign('sign')}
    <span class="rule"></span>
    <span class="name" dir="auto">{label}</span>
    <span class="rule"></span>
  </div>
</div>
{/if}

<style>
  .cover {
    position: relative; aspect-ratio: 2 / 3; width: 100%; border-radius: var(--radius); overflow: hidden;
    background: radial-gradient(circle at 50% 35%, #3a3346, #121016 75%);
    --ink: #f1e7cf; container-type: inline-size;
  }
  .cover.award { --ink: #f0cf7a; }
  .back {
    position: absolute; inset: -14%; display: grid; grid-template-columns: 1fr 1fr; grid-auto-rows: 1fr;
    filter: blur(9px) brightness(0.42) saturate(1.15);
  }
  .back.one { grid-template-columns: 1fr; }
  .back img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .face {
    position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: 6cqi; padding: 12% 9%; text-align: center; color: var(--ink);
    background: radial-gradient(ellipse at center, rgba(0, 0, 0, 0.35), rgba(0, 0, 0, 0) 70%);
  }
  .sign { flex-shrink: 0; width: 30cqi; max-width: 84px; height: auto; filter: drop-shadow(0 2px 6px rgba(0, 0, 0, 0.6)); }
  .rule { flex-shrink: 0; width: 40%; height: 1px; background: linear-gradient(90deg, transparent, var(--ink), transparent); opacity: 0.7; }
  .name {
    font-family: var(--display); font-weight: 700; line-height: 1.15; color: #fff;
    font-size: clamp(9px, 9cqi, 26px); text-wrap: balance; hyphens: auto;
    text-shadow: 0 2px 8px rgba(0, 0, 0, 0.8);
  }
  .mosaic {
    display: grid; grid-template-columns: repeat(2, 1fr); grid-template-rows: repeat(2, 1fr); gap: 2px; background: #0c0b10;
  }
  .mosaic.nine { grid-template-columns: repeat(3, 1fr); grid-template-rows: repeat(3, 1fr); }
  .mosaic img { width: 100%; height: 100%; object-fit: cover; display: block; min-height: 0; }
  .mosaic::after {
    content: ''; position: absolute; inset: 0; pointer-events: none;
    background: radial-gradient(ellipse at center, transparent 55%, rgba(0, 0, 0, 0.45));
    box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.06);
  }
  .badge {
    position: absolute; z-index: 1; top: 6%; inset-inline-start: 6%; width: 22cqi; max-width: 46px; aspect-ratio: 1;
    border-radius: 50%; display: flex; align-items: center; justify-content: center; color: var(--ink);
    background: rgba(12, 10, 16, 0.82); box-shadow: 0 2px 8px rgba(0, 0, 0, 0.6), inset 0 0 0 1px color-mix(in srgb, var(--ink) 45%, transparent);
  }
  .mini { width: 60%; height: 60%; }
</style>
