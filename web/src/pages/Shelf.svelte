<script>
  // A shelf: its films in order, owned ones as posters (a gold rim when
  // encoded and subtitled), missing ones greyed with their year. A missing
  // one opens its details and "Don't want"; unwanted ones wait in a fold.
  import Poster from '../components/Poster.svelte';
  import Collage from '../components/Collage.svelte';
  import Frame from '../components/Frame.svelte';
  import Crumbs from '../components/Crumbs.svelte';
  import Stars from '../components/Stars.svelte';
  import Links from '../components/Links.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { t, has } from '../lib/i18n.js';
  import { runtime } from '../lib/format.js';
  import { shelfLabel, shelfReason } from '../lib/words.js';

  let { id } = $props();
  let sh = $state(null);
  let error = $state('');
  let open = $state(null); // the missing film whose details are shown
  let busy = $state(false);

  function load() {
    return api.get('/api/shelves/' + encodeURIComponent(id)).then((x) => (sh = x));
  }
  $effect(() => {
    sh = null;
    error = '';
    open = null;
    load().catch((e) => (error = e.status === 404 ? t('shelves.not-found') : e.message));
  });

  const kindName = $derived(sh && has('shelves.tab.' + sh.kind) ? t('shelves.tab.' + sh.kind) : sh?.kind);
  const reason = $derived(sh ? shelfReason(sh) : '');
  const label = $derived(sh ? shelfLabel(sh) : '');
  const items = $derived(sh ? sh.items.filter((it) => !it.unwanted) : []);
  const unwanted = $derived(sh ? sh.items.filter((it) => it.unwanted) : []);
  const crumbs = $derived([
    { label: t('shelves.title'), href: links.shelves() },
    ...(sh ? [{ label: kindName, href: links.shelves(sh.kind) }, { label }] : []),
  ]);

  async function mark(m, want) {
    busy = true;
    try {
      const path = '/api/unwanted/' + encodeURIComponent(m.id);
      if (want) await api.del(path);
      else await api.put(path);
      open = null;
      await load();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="page">
  <Crumbs items={crumbs} />
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if sh}
    <header class="top">
      <div class="pic"><Frame kind="shelf" fill={sh.have / Math.max(1, sh.have + sh.want)} gold={sh.gold} complete={sh.complete}><Collage posters={sh.posters} photo={sh.photo} {label} portrait /></Frame></div>
      <div class="words">
        <h1 dir="auto">{label}</h1>
        {#if reason}<p class="muted">{reason}</p>{/if}
        <p class="state">
          <Stars stars={sh.stars} gold={sh.gold} size={26} />
          <span class="count">{t('shelves.have', { have: sh.have, total: sh.have + sh.want })}</span>
          <span class="muted">· {sh.complete ? t('shelves.complete') : t('shelves.missing-n', { n: sh.want })}</span>
        </p>
        {#if sh.gold}<p class="goldnote">{t('shelves.gold')}</p>{/if}
        {#if sh.args?.person_id}<a class="who" href={links.person(sh.args.person_id)} data-person-link>{t('links.person', { name: sh.args.name })}</a>{/if}
      </div>
    </header>

    <div class="grid">
      {#each items as it, i (it.title?.id ?? it.missing.id)}
        {#if it.owned}
          <a class="item" class:gold={it.gold} href={links.title(it.title.id)} data-owned={it.title.id}>
            <Poster title={it.title} />
            <span class="name" dir="auto">{it.title.title}</span>
            <span class="sub">{it.title.year || ''}</span>
          </a>
        {:else}
          <button class="item missing" class:open={open?.id === it.missing.id} onclick={() => (open = open?.id === it.missing.id ? null : it.missing)}
            data-missing={it.missing.id} aria-expanded={open?.id === it.missing.id}>
            <span class="ghost"><Poster title={it.missing} /><span class="badge">{t('shelves.missing')}</span></span>
            <span class="name" dir="auto">{it.missing.title}</span>
            <span class="sub">{it.missing.year || ''}</span>
          </button>
        {/if}
      {/each}
    </div>

    {#if open}
      <section class="details" aria-label={t('shelves.details')} data-details={open.id}>
        <div class="dpic"><Poster title={open} /></div>
        <div class="dwords">
          <h2 dir="auto">{open.title}{#if open.year}{" "}<span class="year">({open.year})</span>{/if}</h2>
          <p class="muted">
            {#if open.runtime_min}{runtime(open.runtime_min)}{/if}
            {#if open.rating} · ★ {open.rating.toFixed(1)}{/if}
            {#if open.imdb_id} · {open.imdb_id}{/if}
          </p>
          {#if open.overview}<p dir="auto">{open.overview}</p>{/if}
          <div class="actions">
            <button class="btn" onclick={() => mark(open, false)} disabled={busy}>{t('shelves.dont-want')}</button>
            <button class="btn ghost" onclick={() => (open = null)}>{t('shelves.close')}</button>
          </div>
        </div>
      </section>
    {/if}

    {#if unwanted.length}
      <details class="fold">
        <summary>{t('shelves.unwanted', { n: unwanted.length })}</summary>
        <p class="muted">{t('shelves.unwanted-hint')}</p>
        <ul>
          {#each unwanted as it (it.missing.id)}
            <li data-unwanted={it.missing.id}>
              <span dir="auto">{it.missing.title}{#if it.missing.year} ({it.missing.year}){/if}</span>
              <button class="btn ghost" onclick={() => mark(it.missing, true)} disabled={busy}>{t('shelves.want-again')}</button>
            </li>
          {/each}
        </ul>
      </details>
    {/if}
    {#if sh.args?.person_id}<Links url={'/api/people/' + encodeURIComponent(sh.args.person_id) + '/links'} notShelf={sh.id} />{/if}
  {:else if !error}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {/if}
</div>

<style>
  .who { align-self: flex-start; font-size: 14px; color: var(--muted); text-decoration: underline; text-underline-offset: 3px; }
  .who:hover { color: var(--accent); }
  .top { display: flex; flex-wrap: wrap; gap: 28px; align-items: flex-end; margin-bottom: 32px; }
  .pic { width: 180px; }
  .words { flex: 1 1 320px; display: flex; flex-direction: column; gap: 10px; }
  .words p { margin: 0; }
  h1 { font-size: clamp(28px, 4vw, 44px); line-height: 1.05; }
  .state { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; font-size: 16px; }
  .count { font-weight: 700; }
  .goldnote { color: #c9971c; font-weight: 600; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 24px 18px; }
  .item { display: flex; flex-direction: column; gap: 6px; min-width: 0; text-align: start; }
  button.item { background: none; border: 0; padding: 0; color: inherit; font: inherit; cursor: pointer; }
  .item :global(.poster) { transition: transform 0.15s; }
  .item:hover :global(.poster) { transform: scale(1.03); }
  .item.gold :global(.poster) { box-shadow: 0 0 0 3px #e8b93c; }
  .ghost { position: relative; display: block; }
  .missing :global(.poster) { filter: grayscale(1); opacity: 0.45; }
  .missing:hover :global(.poster), .missing.open :global(.poster) { opacity: 0.8; }
  .badge {
    position: absolute; top: 8px; inset-inline-start: 8px; padding: 2px 8px; border-radius: 999px;
    background: var(--bg); color: var(--text); font-size: 12px; font-weight: 700;
  }
  .name { font-size: 14px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .missing .name { color: var(--muted); }
  .item:hover .name { color: var(--accent); }
  .sub { font-size: 13px; color: var(--muted); }
  .details {
    display: flex; flex-wrap: wrap; gap: 20px; margin-top: 28px; padding: 18px; border-radius: 14px;
    background: var(--surface); border: 1px solid var(--line);
  }
  .dpic { width: 120px; }
  .dwords { flex: 1 1 300px; display: flex; flex-direction: column; gap: 8px; }
  .dwords p { margin: 0; }
  h2 { font-size: 22px; }
  .year { color: var(--muted); font-weight: 400; }
  .actions { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 6px; }
  .fold { margin-top: 32px; }
  .fold summary { cursor: pointer; min-height: 44px; display: flex; align-items: center; font-weight: 600; }
  .fold ul { list-style: none; padding: 0; margin: 8px 0 0; display: flex; flex-direction: column; gap: 6px; }
  .fold li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 4px 12px; border-radius: 10px; background: var(--surface); }
  @media (max-width: 720px) {
    .pic { width: 140px; }
    .grid { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px 10px; }
  }
</style>
