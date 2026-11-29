<script>
  import Collage from './Collage.svelte';
  import { links } from '../lib/paths.js';
  import { t } from '../lib/i18n.js';
  import { journeyLabel, journeyReason } from '../lib/words.js';
  // A journey as a card: its picture, name, why, and the profile's place.
  let { journey } = $props();
  const label = $derived(journeyLabel(journey));
</script>

<a class="card" href={links.journey(journey.id)} data-journey={journey.id}>
  <Collage posters={journey.posters} photo={journey.photo} {label} portrait={!!journey.args?.person_id} />
  <span class="name" dir="auto">{label}</span>
  <span class="sub">{journeyReason(journey)}</span>
  {#if journey.started}
    <span class="mine">{journey.finished ? t('journeys.seen') : t('journeys.progress', { seen: journey.seen, count: journey.count })}</span>
  {/if}
</a>

<style>
  .card { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .card :global(.collage) { transition: transform 0.15s; }
  .card:hover :global(.collage) { transform: scale(1.02); }
  .name { font-size: 15px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { font-size: 13px; color: var(--muted); }
  .mine { font-size: 13px; color: var(--accent); font-weight: 600; }
  .card:hover .name { color: var(--accent); }
</style>
