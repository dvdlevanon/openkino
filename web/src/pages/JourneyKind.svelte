<script>
  import { nameThisPage } from '../lib/pagetitle.svelte.js';
  // A kind of journey: its groups (an era's decades) when it has them,
  // else its journeys as cards, the profile's own first.
  import Collage from '../components/Collage.svelte';
  import JourneyCard from '../components/JourneyCard.svelte';
  import Crumbs from '../components/Crumbs.svelte';
  import { api } from '../lib/api.js';
  import { links, query } from '../lib/paths.js';
  import { t, has } from '../lib/i18n.js';
  import { groupName } from '../lib/words.js';

  let { kind, group } = $props();
  const kindName = $derived(has('journeys.kind.' + kind) ? t('journeys.kind.' + kind) : kind);
  $effect(() => nameThisPage(group ? groupName(kind, group) : kindName));

  let data = $state(null);
  let error = $state('');
  $effect(() => {
    const q = query({ kind, group });
    data = null;
    error = '';
    api.get('/api/journeys' + q).then((d) => (data = d)).catch((e) => (error = e.message));
  });

  const crumbs = $derived([
    { label: t('journeys.title'), href: links.journeys() },
    group ? { label: kindName, href: links.journeys(kind) } : { label: kindName },
    ...(group ? [{ label: groupName(kind, group) }] : []),
  ]);
</script>

<div class="page">
  <Crumbs items={crumbs} />
  <h1>{group ? groupName(kind, group) : kindName}</h1>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !data}
    {#if !error}<p class="muted" aria-busy="true">{t('loading')}</p>{/if}
  {:else if data.groups?.length}
    <div class="grid">
      {#each data.groups as g (g.id)}
        <a class="group" href={links.journeys(kind, g.id)} data-group={g.id}>
          <Collage posters={g.posters} label={groupName(kind, g.id)} />
          <span class="name">{groupName(kind, g.id)}</span>
          <span class="sub">{t('journeys.kinds', { n: g.count })}</span>
        </a>
      {/each}
    </div>
  {:else if !data.journeys.length}
    <p class="muted">{t('journeys.none')}</p>
  {:else}
    <div class="grid" class:people={kind === 'director' || kind === 'actor'}>
      {#each data.journeys as j (j.id)}
        <JourneyCard journey={j} />
      {/each}
    </div>
  {/if}
</div>

<style>
  h1 { font-size: 28px; margin-bottom: 24px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 28px 20px; }
  .grid.people { grid-template-columns: repeat(auto-fill, minmax(160px, 1fr)); }
  .group { display: flex; flex-direction: column; gap: 6px; }
  .name { font-size: 18px; font-weight: 600; }
  .sub { font-size: 13px; color: var(--muted); }
  .group:hover .name { color: var(--accent); }
  @media (max-width: 720px) {
    .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px 14px; }
    .grid.people { grid-template-columns: repeat(3, minmax(0, 1fr)); }
    .name { font-size: 15px; }
  }
</style>
