<script>
  import { nameThisPage } from '../lib/pagetitle.svelte.js';
  import Empty from '../components/Empty.svelte';
  import Grid from '../components/Grid.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router, navigate } from '../lib/router.svelte.js';
  import { src, initials, meta } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import { typing } from '../lib/osk.svelte.js';
  import { kindName } from '../lib/words.js';

  const q = router.query.get('q')?.trim() || '';
  nameThisPage(q ? t('search.results', { q }) : t('search.label'));
  let found = $state(null);
  let error = $state('');
  if (q) api.get('/api/search?q=' + encodeURIComponent(q)).then((r) => (found = r)).catch((e) => (error = e.message));
  const empty = $derived(found && !found.titles.length && !found.people.length && !found.companies.length);

  // Phones have no search box in the header: this one.
  let text = $state(q);
  let timer;
  function typed() {
    clearTimeout(timer);
    timer = setTimeout(() => text.trim() && navigate(links.search(text.trim()), { replace: true }), 300);
  }
</script>

<div class="page">
  <form class="box" role="search" onsubmit={(e) => { e.preventDefault(); clearTimeout(timer); if (text.trim()) navigate(links.search(text.trim()), { replace: true }); }}>
    <input type="search" use:typing bind:value={text} oninput={typed} placeholder={t('search.placeholder')} aria-label={t('search.library')} />
  </form>
  <h1 class:visually-hidden={empty}>{q ? t('search.results', { q }) : t('search.label')}</h1>
  {#if !q}
    <p class="muted">{t('search.hint')}</p>
  {:else if error}
    <p class="error" role="alert">{error}</p>
  {:else if !found}
    <p class="muted" aria-busy="true">{t('search.searching')}</p>
  {:else if empty}
    <Empty icon="search" title={t('search.nothing', { q })} hint={t('search.nothing-hint')} />
  {:else}
    {#if found.titles.length}
      <section>
        <h2 class="section-title">{t('search.titles')}</h2>
        <Grid>
          {#each found.titles as x (x.id)}
            <TitleCard title={x} sub={meta(x.year, kindName(x.kind))} showProgress />
          {/each}
        </Grid>
      </section>
    {/if}
    {#if found.people.length}
      <section>
        <h2 class="section-title">{t('search.people')}</h2>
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
        <h2 class="section-title">{t('search.companies')}</h2>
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
  .box { display: none; margin-bottom: 20px; }
  .box input {
    width: 100%; min-height: 48px; padding: 0 14px; border-radius: 10px; border: 1px solid var(--border);
    background: var(--surface); color: var(--text); font-size: 16px;
  }
  @media (max-width: 720px) {
    .box { display: flex; align-items: center; gap: 8px; }
    h1 { font-size: 22px; }
  }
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
