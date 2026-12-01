<script>
  // Where a title or a person leads: the journeys and shelves it is on,
  // as one row of cards. The page it is shown on is left out: notJourney
  // or notShelf (a person's journey and shelf may share an id).
  import Row from './Row.svelte';
  import JourneyCard from './JourneyCard.svelte';
  import ShelfCard from './ShelfCard.svelte';
  import { api } from '../lib/api.js';
  import { t } from '../lib/i18n.js';

  let { url, notJourney = '', notShelf = '', label = t('links.title') } = $props();
  let data = $state(null);
  $effect(() => {
    const u = url;
    data = null;
    api.get(u).then((d) => { if (u === url) data = d; }).catch(() => {}); // the row is extra: no row on an error
  });
  const journeys = $derived(data ? data.journeys.filter((j) => j.id !== notJourney) : []);
  const shelves = $derived(data ? data.shelves.filter((s) => s.id !== notShelf) : []);
</script>

{#if journeys.length || shelves.length}
  <div class="links" data-links>
    <Row {label} id="row-links">
      {#each journeys as j (j.id)}<JourneyCard journey={j} tag={t('links.journey')} />{/each}
      {#each shelves as s (s.id)}<ShelfCard shelf={s} tag={t('links.shelf')} />{/each}
    </Row>
  </div>
{/if}
