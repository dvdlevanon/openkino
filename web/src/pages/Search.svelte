<script>
  import Grid from '../components/Grid.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router } from '../lib/router.svelte.js';
  import { src, initials, meta } from '../lib/format.js';

  const q = router.query.get('q')?.trim() || '';
  let found = $state(null);
  let error = $state('');
  if (q) api.get('/api/search?q=' + encodeURIComponent(q)).then((r) => (found = r)).catch((e) => (error = e.message));
  const empty = $derived(found && !found.titles.length && !found.people.length && !found.companies.length);
</script>

<div class="page">
  <h1>{q ? `Results for “${q}”` : 'Search'}</h1>
  {#if !q}
    <p class="muted">Type a title, an actor, a director or a company in the search box.</p>
  {:else if error}
    <p class="error" role="alert">{error}</p>
  {:else if !found}
    <p class="muted" aria-busy="true">Searching…</p>
  {:else if empty}
    <p class="muted">Nothing in the library matches “{q}”.</p>
  {:else}
    {#if found.titles.length}
      <section>
        <h2 class="section-title">Titles</h2>
        <Grid>
          {#each found.titles as t (t.id)}
            <TitleCard title={t} sub={meta(t.year, t.kind === 'series' ? 'Series' : '')} showProgress />
          {/each}
        </Grid>
      </section>
    {/if}
    {#if found.people.length}
      <section>
        <h2 class="section-title">People</h2>
        <div class="list">
          {#each found.people as p (p.id)}
            <a class="item" href={links.person(p.id)}>
              <span class="pic">{#if p.photo}<img src={src(p.photo, 200)} alt="" />{:else}{initials(p.name)}{/if}</span>
              <span class="name">{p.name}</span>
            </a>
          {/each}
        </div>
      </section>
    {/if}
    {#if found.companies.length}
      <section>
        <h2 class="section-title">Companies</h2>
        <div class="list">
          {#each found.companies as c (c.id)}
            <a class="item" href={links.company(c.id)}>
              <span class="pic logo">{#if c.logo}<img src={src(c.logo, 200)} alt="" />{:else}{initials(c.name)}{/if}</span>
              <span class="name">{c.name}</span>
            </a>
          {/each}
        </div>
      </section>
    {/if}
  {/if}
</div>

<style>
  h1 { font-size: 28px; margin-bottom: 24px; }
  section { margin-bottom: 40px; }
  .list { display: flex; flex-wrap: wrap; gap: 12px; }
  .item {
    display: flex; align-items: center; gap: 12px; min-height: 64px; padding: 8px 16px 8px 8px;
    border-radius: var(--radius); background: var(--surface); border: 1px solid var(--line);
  }
  .item:hover { background: var(--surface-2); }
  .pic {
    width: 48px; height: 48px; border-radius: 8px; background: var(--surface-2); overflow: hidden;
    display: flex; align-items: center; justify-content: center; font-weight: 600; color: var(--muted);
  }
  .pic img { width: 100%; height: 100%; object-fit: cover; }
  .pic.logo img { object-fit: contain; filter: brightness(0) invert(0.9); padding: 4px; }
  .name { font-weight: 600; }
</style>
