<script>
  import Collage from './Collage.svelte';
  import Frame from './Frame.svelte';
  import { links } from '../lib/paths.js';
  import { t } from '../lib/i18n.js';
  import { journeyLabel, journeyReason } from '../lib/words.js';
  // A journey as a card: its picture, name, why, and the profile's place.
  // tag names the card's kind where journeys and shelves sit together.
  let { journey, tag = '' } = $props();
  const label = $derived(journeyLabel(journey));
</script>

<a class="card" href={links.journey(journey.id)} data-journey={journey.id}>
  <Frame kind="journey" fill={journey.started ? journey.seen / Math.max(1, journey.count) : null}>
    <Collage posters={journey.posters} photo={journey.photo} {label} portrait={!!journey.args?.person_id} />
  </Frame>
  {#if tag}<span class="tag">{tag}</span>{/if}
  <span class="name" dir="auto">{label}</span>
  <span class="sub">{journeyReason(journey)}</span>
  {#if journey.started}
    <span class="mine">{journey.finished ? t('journeys.seen') : t('journeys.progress', { seen: journey.seen, count: journey.count })}</span>
  {/if}
</a>

<style>
  .card { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .card :global(.frame) { transition: transform 0.15s; }
  .card:hover :global(.frame) { transform: scale(1.02); }
  .tag { font-size: 11px; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); margin-bottom: -4px; }
  .name { font-size: 15px; font-weight: 600; line-height: 1.3; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; overflow-wrap: break-word; text-wrap: balance; }
  .sub { font-size: 13px; color: var(--muted); }
  .mine { font-size: 13px; color: var(--accent); font-weight: 600; }
  .card:hover .name { color: var(--accent); }
</style>
