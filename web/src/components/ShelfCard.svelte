<script>
  import Collage from './Collage.svelte';
  import Frame from './Frame.svelte';
  import Stars from './Stars.svelte';
  import { links } from '../lib/paths.js';
  import { t } from '../lib/i18n.js';
  import { shelfLabel } from '../lib/words.js';
  // A shelf as a card: the person's photo (else posters), name, how full
  // it is and its stars.
  // tag names the card's kind where journeys and shelves sit together.
  let { shelf, tag = '' } = $props();
  const label = $derived(shelfLabel(shelf));
</script>

<a class="card" class:complete={shelf.complete} class:gold={shelf.gold} href={links.shelf(shelf.id)} data-shelf={shelf.id}>
  <Frame kind="shelf" fill={shelf.have / Math.max(1, shelf.have + shelf.want)} gold={shelf.gold}>
    <Collage posters={shelf.posters} photo={shelf.photo} {label} portrait />
  </Frame>
  {#if tag}<span class="tag">{tag}</span>{/if}
  <span class="name" dir="auto">{label}</span>
  <span class="row">
    <Stars stars={shelf.stars} gold={shelf.gold} size={16} />
    <span class="count">{t('shelves.have', { have: shelf.have, total: shelf.have + shelf.want })}</span>
  </span>
  <span class="sub">{shelf.complete ? t('shelves.complete') : t('shelves.missing-n', { n: shelf.want })}</span>
</a>

<style>
  .card { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .card :global(.frame) { transition: transform 0.15s; }
  .card:hover :global(.frame) { transform: scale(1.02); }
  .card.gold :global(.collage) { box-shadow: 0 0 0 3px #e8b93c; }
  .tag { font-size: 11px; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); margin-bottom: -4px; }
  .name { font-size: 15px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .card:hover .name { color: var(--accent); }
  .row { display: flex; align-items: center; gap: 8px; }
  .count { font-size: 13px; font-weight: 600; }
  .sub { font-size: 13px; color: var(--muted); }
  .complete .sub { color: var(--accent); font-weight: 600; }
</style>
