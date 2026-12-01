<script>
  // What tells a journey from a shelf at a glance, around its picture.
  // A journey is a run of films: a film strip with sprocket holes and a
  // route badge; fill is how far the profile is, once started. A shelf is
  // to be filled: the picture stands on a wooden ledge with a gauge of how
  // full it is (gold when gold) and a books badge.
  let { kind, fill = null, gold = false, small = false, children } = $props();
  const pct = $derived(fill === null ? null : Math.round(Math.max(0, Math.min(1, fill)) * 100));
</script>

<div class="frame {kind}" class:small data-frame={kind}>
  <div class="inner">
    {@render children()}
    {#if !small}<span class="badge" aria-hidden="true">
      {#if kind === 'journey'}
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="6" cy="19" r="2"></circle><path d="M8 19h7a3.5 3.5 0 0 0 0-7H9a3.5 3.5 0 0 1 0-7h9"></path><path d="M18 2v6l3-1.5L18 5"></path>
        </svg>
      {:else}
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M5 4v15M9 4v15M13 6v13M16.5 5.5l3.5 13"></path><path d="M2 21h20"></path>
        </svg>
      {/if}
    </span>{/if}
    {#if kind === 'journey' && pct !== null}<span class="trip"><span style="width: {pct}%"></span></span>{/if}
  </div>
  {#if kind === 'shelf'}<span class="ledge" class:gold><span class="gauge" style="width: {pct ?? 0}%"></span></span>{/if}
</div>

<style>
  .frame { position: relative; }
  .inner { position: relative; }
  .badge {
    position: absolute; top: 8px; inset-inline-start: 8px; width: 30px; height: 30px; border-radius: 50%;
    display: flex; align-items: center; justify-content: center; color: #fff;
    background: rgba(10, 10, 14, 0.72); box-shadow: 0 1px 4px rgba(0, 0, 0, 0.5);
  }
  .badge svg { width: 17px; height: 17px; }

  /* Journey: a strip of film, dark whatever the theme, holes down both sides. */
  .journey { padding: 8px 14px; border-radius: var(--radius); background: #0b0b0d; }
  .journey::before, .journey::after {
    content: ''; position: absolute; top: 6px; bottom: 6px; width: 6px;
    background: repeating-linear-gradient(to bottom, rgba(236, 232, 222, 0.85) 0 7px, transparent 7px 14px);
    border-radius: 1px;
  }
  .journey::before { inset-inline-start: 4px; }
  .journey::after { inset-inline-end: 4px; }
  .journey :global(.collage) { border-radius: 2px; }
  .journey .badge { background: var(--accent); color: #111; }
  .trip { position: absolute; inset-inline: 0; bottom: 0; height: 5px; background: rgba(0, 0, 0, 0.55); }
  .trip span { display: block; height: 100%; background: var(--accent); }

  /* Shelf: the picture stands on a wooden ledge that fills up. */
  .journey.small { padding: 4px 8px; }
  .journey.small::before, .journey.small::after { width: 3px; top: 3px; bottom: 3px; background: repeating-linear-gradient(to bottom, rgba(236, 232, 222, 0.85) 0 4px, transparent 4px 8px); }
  .journey.small::before { inset-inline-start: 2.5px; }
  .journey.small::after { inset-inline-end: 2.5px; }
  .small .trip { height: 3px; }
  .shelf .badge { background: #7a5230; color: #f6ead6; }
  .ledge {
    position: relative; display: block; height: 14px; margin: 0 -6px; border-radius: 3px; overflow: hidden;
    background: linear-gradient(to bottom, #a8774a 0, #7a5230 35%, #5a3a1f 100%);
    box-shadow: 0 8px 12px -6px rgba(0, 0, 0, 0.7);
  }
  .gauge { position: absolute; inset-inline-start: 0; top: 0; height: 4px; background: #f0e6d0; }
  .ledge.gold .gauge { background: #e8b93c; box-shadow: 0 0 6px #e8b93c; }
</style>
