<script>
  import { nameThisPage } from '../lib/pagetitle.svelte.js';
  import Grid from '../components/Grid.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import { api } from '../lib/api.js';
  import { src, meta } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import { kindName } from '../lib/words.js';

  let { id } = $props();
  let company = $state(null);
  let error = $state('');
  // The page is made anew for each route, so loading once is enough.
  function load() {
    api.get('/api/companies/' + encodeURIComponent(id)).then((c) => {
      company = c;
      nameThisPage(c.name);
    }).catch((e) => (error = e.status === 404 ? t('company.not-found') : e.message));
  }
  load();
</script>

<div class="page">
  {#if company}
    <section class="top">
      {#if company.logo}<div class="logo"><img src={src(company.logo, 400)} alt="" /></div>{/if}
      <div>
        <span class="kicker">{t('company.kicker')}</span>
        <h1>{company.name}</h1>
      </div>
    </section>
    <h2 class="section-title">{t('library.in')} · {company.titles.length}</h2>
    <Grid min={176}>
      {#each company.titles as x (x.id)}
        <TitleCard title={x} sub={meta(x.year, kindName(x.kind))} showProgress />
      {/each}
    </Grid>
  {:else if error}
    <h1>{t('not-found')}</h1><p class="muted" role="alert">{error}</p>
  {:else}
    <p class="muted" aria-busy="true">{t('loading')}</p>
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
