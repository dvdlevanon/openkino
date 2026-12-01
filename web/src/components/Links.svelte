<script>
  // Where a title or a person leads: the journeys and shelves it is on,
  // as one row of cards. data is the links when the page has them, else
  // they are fetched from url. only: 'shelves' leaves the journeys out.
  // The page it is shown on is left out: notJourney or notShelf (a
  // person's journey and shelf may share an id).
  import Row from './Row.svelte';
  import JourneyCard from './JourneyCard.svelte';
  import ShelfCard from './ShelfCard.svelte';
  import { api } from '../lib/api.js';
  import { t } from '../lib/i18n.js';

  let { url = '', data: given = null, only = '', notJourney = '', notShelf = '', label = '' } = $props();
  let fetched = $state(null);
  $effect(() => {
    const u = url;
    fetched = null;
    if (!u) return;
    api.get(u).then((d) => { if (u === url) fetched = d; }).catch(() => {}); // the row is extra: no row on an error
  });
  const data = $derived(given ?? fetched);
  const journeys = $derived(data && only !== 'shelves' ? data.journeys.filter((j) => j.id !== notJourney) : []);
  const shelves = $derived(data ? data.shelves.filter((s) => s.id !== notShelf) : []);
  const heading = $derived(label || (only === 'shelves' ? t('links.shelves') : t('links.title')));
</script>

{#if journeys.length || shelves.length}
  <div class="links" data-links>
    <Row label={heading} id="row-links">
      {#each journeys as j (j.id)}<JourneyCard journey={j} tag={t('links.journey')} />{/each}
      {#each shelves as s (s.id)}<ShelfCard shelf={s} tag={only === 'shelves' ? '' : t('links.shelf')} />{/each}
    </Row>
  </div>
{/if}
