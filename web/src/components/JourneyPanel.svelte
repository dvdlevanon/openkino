<script>
  // A title's journeys, beside it: each a small film strip, its name,
  // where the title sits in it and the profile's place. One click to the
  // journey.
  import Collage from './Collage.svelte';
  import Frame from './Frame.svelte';
  import { links } from '../lib/paths.js';
  import { t } from '../lib/i18n.js';
  import { journeyLabel } from '../lib/words.js';
  let { journeys = [] } = $props();
</script>

{#if journeys.length}
  <aside class="journeys" aria-labelledby="journeys-h" data-journey-panel>
    <h2 id="journeys-h">
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <circle cx="6" cy="19" r="2"></circle><path d="M8 19h7a3.5 3.5 0 0 0 0-7H9a3.5 3.5 0 0 1 0-7h9"></path><path d="M18 2v6l3-1.5L18 5"></path>
      </svg>
      {t('links.on-journeys')}
    </h2>
    {#each journeys as j (j.id)}
      <a class="item" href={links.journey(j.id)} data-journey={j.id}>
        <div class="thumb">
          <Frame kind="journey" small fill={j.started ? j.seen / Math.max(1, j.count) : null}>
            <Collage posters={j.posters} photo={j.photo} label={journeyLabel(j)} portrait />
          </Frame>
        </div>
        <div class="text">
          <span class="t" dir="auto">{journeyLabel(j)}</span>
          {#if j.at}<span class="muted">{t('links.at', { at: j.at, count: j.count })}</span>{/if}
          {#if j.started}
            <span class="why">{j.finished ? t('journeys.seen') : t('journeys.progress', { seen: j.seen, count: j.count })}</span>
          {/if}
        </div>
      </a>
    {/each}
  </aside>
{/if}

<style>
  .journeys { display: flex; flex-direction: column; gap: 8px; }
  h2 { display: flex; align-items: center; gap: 8px; font-size: 20px; margin-bottom: 4px; }
  h2 svg { color: var(--accent); }
  .item { display: flex; gap: 14px; padding: 8px; border-radius: var(--radius); }
  .item:hover { background: var(--surface-2); }
  .item:hover .t { color: var(--accent); }
  .thumb { flex: 0 0 72px; }
  .text { display: flex; flex-direction: column; justify-content: center; gap: 4px; min-width: 0; }
  .t { font-weight: 600; }
  .text .muted { font-size: 13px; }
  .why { font-size: 12px; color: var(--accent); font-weight: 600; }
</style>
