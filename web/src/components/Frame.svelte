<script>
  // What tells a journey from a shelf at a glance, around its picture.
  // A journey is a run of films: a film strip with sprocket holes and a
  // route badge; fill is how far the profile is, once started. A shelf is
  // a collection: a velvet display case with a brass rim and glass over
  // the picture, a brass gauge of how full it is, glowing when complete
  // and gilded when gold; plate is its nameplate, inside the case.
  let { kind, fill = null, gold = false, complete = false, small = false, plate = null, children } = $props();
  const pct = $derived(fill === null ? null : Math.round(Math.max(0, Math.min(1, fill)) * 100));
</script>

<div class="frame {kind}" class:small class:complete class:gold data-frame={kind}>
  <div class="inner">
    {@render children()}
    {#if kind === 'shelf'}<span class="glass" aria-hidden="true"></span>{/if}
    {#if !small && kind === 'journey'}
      <span class="badge" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="6" cy="19" r="2"></circle><path d="M8 19h7a3.5 3.5 0 0 0 0-7H9a3.5 3.5 0 0 1 0-7h9"></path><path d="M18 2v6l3-1.5L18 5"></path>
        </svg>
      </span>
    {/if}
    {#if kind === 'journey' && pct !== null}<span class="trip"><span style="width: {pct}%"></span></span>{/if}
  </div>
  {#if kind === 'shelf'}
    <span class="gauge" aria-hidden="true"><span style="width: {pct ?? 0}%"></span></span>
    {#if plate}<div class="plate">{@render plate()}</div>{/if}
  {/if}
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

  /* Shelf: a display case. Velvet inside a brass rim, glass over the
     picture; the rim glows when complete, and all of it is gilded when gold. */
  .shelf {
    --brass: linear-gradient(135deg, #8a6a2c, #e2c27a 30%, #a07d34 55%, #f0d896 80%, #8a6a2c);
    padding: 10px; border-radius: calc(var(--radius) + 4px);
    background: radial-gradient(ellipse at 50% 20%, #5a1e2e, #2a0c16 70%, #1a0610);
    border: 3px solid #b08d45;
    box-shadow: inset 0 2px 10px rgba(0, 0, 0, 0.7), 0 10px 22px -10px rgba(0, 0, 0, 0.8);
  }
  .shelf :global(.collage) { border-radius: 3px; box-shadow: 0 4px 12px rgba(0, 0, 0, 0.6); }
  .shelf.small { padding: 5px; border-width: 2px; }
  .glass {
    position: absolute; inset: 0; pointer-events: none; border-radius: 3px;
    background: linear-gradient(125deg, rgba(255, 255, 255, 0.22) 0%, rgba(255, 255, 255, 0.05) 28%, transparent 30%, transparent 70%, rgba(255, 255, 255, 0.07) 85%, transparent);
  }
  .shelf.complete { border-color: #e2c27a; box-shadow: 0 0 16px rgba(240, 210, 130, 0.55), inset 0 2px 10px rgba(0, 0, 0, 0.7); }
  .shelf.gold { background: radial-gradient(ellipse at 50% 20%, #7a5a1a, #3a2808 75%); border-color: #f0d896; box-shadow: 0 0 22px rgba(240, 200, 90, 0.8), inset 0 2px 10px rgba(0, 0, 0, 0.6); }
  .gauge { display: block; height: 4px; margin-top: 8px; border-radius: 2px; background: rgba(0, 0, 0, 0.45); overflow: hidden; }
  .gauge span { display: block; height: 100%; background: var(--brass); }
  .plate {
    margin-top: 8px; padding: 6px 10px; border-radius: 4px; text-align: center; color: #2a1606;
    background: var(--brass); box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.5), 0 1px 3px rgba(0, 0, 0, 0.6);
  }
  .plate :global(svg) { stroke: rgba(42, 22, 6, 0.55); }
  .plate :global(svg.on) { fill: #2a1606; stroke: #2a1606; filter: none; }
</style>
