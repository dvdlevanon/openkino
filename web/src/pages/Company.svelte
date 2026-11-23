<script>
  import Grid from '../components/Grid.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import { api } from '../lib/api.js';
  import { src, meta } from '../lib/format.js';

  let { id } = $props();
  let company = $state(null);
  let error = $state('');
  // The page is made anew for each route, so loading once is enough.
  function load() {
    api.get('/api/companies/' + encodeURIComponent(id)).then((c) => {
      company = c;
      document.title = c.name + ' · openkino';
    }).catch((e) => (error = e.status === 404 ? 'This company is not in the library.' : e.message));
  }
  load();
</script>

<div class="page">
  {#if company}
    <section class="top">
      {#if company.logo}<div class="logo"><img src={src(company.logo, 400)} alt="" /></div>{/if}
      <div>
        <span class="kicker">COMPANY</span>
        <h1>{company.name}</h1>
      </div>
    </section>
    <h2 class="section-title">In your library · {company.titles.length}</h2>
    <Grid min={176}>
      {#each company.titles as t (t.id)}
        <TitleCard title={t} sub={meta(t.year, t.kind === 'series' ? 'Series' : '')} showProgress />
      {/each}
    </Grid>
  {:else if error}
    <h1>Not found</h1><p class="muted" role="alert">{error}</p>
  {:else}
    <p class="muted" aria-busy="true">Loading…</p>
  {/if}
</div>

<style>
  .top { display: flex; flex-wrap: wrap; align-items: center; gap: 32px; margin-bottom: 40px; }
  .logo {
    width: 240px; height: 120px; padding: 20px; border-radius: 14px; background: var(--surface);
    display: flex; align-items: center; justify-content: center;
  }
  .logo img { max-width: 100%; max-height: 100%; object-fit: contain; filter: brightness(0) invert(0.9); }
  .kicker { font-size: 13px; font-weight: 600; letter-spacing: 0.08em; color: var(--muted); }
  h1 { font-size: clamp(32px, 4vw, 48px); font-weight: 700; margin-top: 8px; }
</style>
