<script>
  import Collage from './Collage.svelte';
  import ListCover from './ListCover.svelte';
  import Frame from './Frame.svelte';
  import Stars from './Stars.svelte';
  import { links } from '../lib/paths.js';
  import { t } from '../lib/i18n.js';
  import { shelfLabel } from '../lib/words.js';
  // A shelf as a card: a display case with the person's photo (a list's
  // cover, else posters), its name and stars on a brass plate, and how full it is.
  // tag names the card's kind where journeys and shelves sit together.
  let { shelf, tag = '' } = $props();
  const label = $derived(shelfLabel(shelf));
</script>

<a class="card" class:complete={shelf.complete} href={links.shelf(shelf.id)} data-shelf={shelf.id}>
  {#if tag}<span class="tag">{tag}</span>{/if}
  <Frame kind="shelf" fill={shelf.have / Math.max(1, shelf.have + shelf.want)} gold={shelf.gold} complete={shelf.complete}>
    {#if shelf.kind === 'list'}<ListCover list={shelf.args?.list} {label} posters={shelf.posters} />{:else}<Collage posters={shelf.posters} photo={shelf.photo} {label} portrait />{/if}
    {#snippet plate()}
      <span class="name" dir="auto">{label}</span>
      <Stars stars={shelf.stars} gold={shelf.gold} size={15} />
    {/snippet}
  </Frame>
  <span class="sub">
    <b>{t('shelves.have', { have: shelf.have, total: shelf.have + shelf.want })}</b>
    · {shelf.complete ? t('shelves.complete') : t('shelves.missing-n', { n: shelf.want })}
  </span>
</a>

<style>
  .card { display: flex; flex-direction: column; gap: 8px; min-width: 0; container-type: inline-size; }
  .card :global(.frame) { transition: transform 0.15s; }
  .card:hover :global(.frame) { transform: scale(1.02); }
  .tag { font-size: 11px; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); margin-bottom: -4px; }
  .name {
    font-size: clamp(11px, 8cqi, 14px); font-weight: 700; letter-spacing: 0.02em; font-variant: small-caps;
    line-height: 1.2; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; overflow-wrap: break-word; text-wrap: balance; text-shadow: 0 1px 0 rgba(255, 255, 255, 0.35);
  }
  .sub { font-size: 13px; color: var(--muted); }
  .sub b { color: var(--text); }
  .complete .sub { color: var(--accent); font-weight: 600; }
</style>
