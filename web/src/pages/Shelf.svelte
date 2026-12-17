<script>
  import { nameThisPage } from '../lib/pagetitle.svelte.js';
  // A shelf: its films in order, owned ones as posters (a gold rim when
  // encoded and subtitled), missing ones greyed with their year. A missing
  // one opens its details and "Don't want"; unwanted ones wait in a fold.
  import Poster from '../components/Poster.svelte';
  import Collage from '../components/Collage.svelte';
  import ListCover from '../components/ListCover.svelte';
  import { listSources } from '../lib/lists.js';
  import Frame from '../components/Frame.svelte';
  import Crumbs from '../components/Crumbs.svelte';
  import Stars from '../components/Stars.svelte';
  import Links from '../components/Links.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { t, has } from '../lib/i18n.js';
  import { runtime, copyText } from '../lib/format.js';
  import MissingNames from '../components/MissingNames.svelte';
  import { shelfLabel, shelfReason, genreName } from '../lib/words.js';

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
  $effect(() => nameThisPage(label));
  // A list's about box: what it is, how it was made, and its sources.
  const list = $derived(sh?.kind === 'list' ? sh.args?.list : '');
  const about = $derived(list && has('shelves.about.' + list)
    ? t('shelves.about.' + list, { decade: Number(sh.args?.decade), genre: sh.args?.genre ? genreName(sh.args.genre) : '' })
    : '');
  const sources = $derived(list ? listSources(list, sh.args) : []);
  // A person's shelf says who they are: the shelf's role first, then the
  // others they have here, most titles first; the bio, folded when long.
  const who = $derived.by(() => {
    if (!sh?.person) return null;
    const r = sh.person.roles || {};
    const roles = Object.keys(r).filter((k) => has('role.' + k))
      .sort((a, b) => Number(b === sh.kind) - Number(a === sh.kind) || r[b] - r[a]);
    return { bio: sh.person.bio || '', source: sh.person.bio_source || '', roles: roles.map((k) => t('shelves.who.role', { role: t('role.' + k), n: r[k] })) };
  });
  let more = $state(false);
  const items = $derived(sh ? sh.items.filter((it) => !it.unwanted) : []);
  const unwanted = $derived(sh ? sh.items.filter((it) => it.unwanted) : []);
  const crumbs = $derived([
    { label: t('shelves.title'), href: links.shelves() },
    ...(sh ? [{ label: kindName, href: links.shelves(sh.kind) }, { label }] : []),
  ]);

  // A shelf's missing films (not the unwanted), to export as text.
  const films = $derived(items.filter((it) => !it.owned && it.missing?.kind === 'movie').length);

  // copyName puts a missing film's name and year on the clipboard.
  let copiedId = $state('');
  async function copyName(m) {
    if (await copyText(m.title + (m.year ? ` (${m.year})` : ''))) {
      copiedId = m.id;
      setTimeout(() => { if (copiedId === m.id) copiedId = ''; }, 1500);
    }
  }
  function key(e) {
    if (e.key === 'Escape' && open) open = null;
  }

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

<svelte:document onkeydown={key} />

<div class="page">
  <Crumbs items={crumbs} />
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if sh}
    <header class="top">
      <div class="pic"><Frame kind="shelf" fill={sh.have / Math.max(1, sh.have + sh.want)} gold={sh.gold} complete={sh.complete}>{#if sh.kind === 'list'}<ListCover list={sh.args?.list} {label} posters={sh.posters} />{:else}<Collage posters={sh.posters} photo={sh.photo} {label} portrait />{/if}</Frame></div>
      <div class="words">
        <h1 dir="auto">{label}</h1>
        {#if reason}<p class="muted">{reason}</p>{/if}
        <p class="state">
          <Stars stars={sh.stars} gold={sh.gold} size={26} />
          <span class="count">{t('shelves.have', { have: sh.have, total: sh.have + sh.want })}</span>
          <span class="muted">· {sh.complete ? t('shelves.complete') : t('shelves.missing-n', { n: sh.want })}</span>
        </p>
        {#if films}<p class="namesrow"><MissingNames shelf={id} file={`${label} - missing.txt`.replace(/[\\/:*?"<>|]/g, '')} onerror={(m) => (error = m)} /></p>{/if}
        {#if sh.gold}<p class="goldnote">{t('shelves.gold')}</p>{/if}
        {#if who}
          <section class="about person" data-who={sh.args.person_id}>
            <h2>{t('shelves.who', { name: sh.args.name })}</h2>
            {#if who.roles.length}<p class="roles">{who.roles.join(' · ')}</p>{/if}
            {#if who.bio}
              <p class="bio" class:folded={!more} dir="auto">{who.bio}</p>
              {#if who.bio.length > 360}<button class="morebtn" onclick={() => (more = !more)} aria-expanded={more}>{more ? t('shelves.who.less') : t('shelves.who.more')}</button>{/if}
              {#if who.source}<a class="src" href={who.source} target="_blank" rel="noopener noreferrer" data-bio-source>{t('bio.from-wikipedia')}</a>{/if}
            {/if}
            <a class="who" href={links.person(sh.args.person_id)} data-person-link>{t('links.person', { name: sh.args.name })}</a>
          </section>
        {:else if sh.args?.person_id}<a class="who" href={links.person(sh.args.person_id)} data-person-link>{t('links.person', { name: sh.args.name })}</a>{/if}
        {#if about}
          <section class="about" data-about={list}>
            <h2>{t('shelves.about')}</h2>
            <p>{about}</p>
            {#if sources.some((s) => s.key === 'wikidata')}<p class="muted small">{t('shelves.about.footer')}</p>{/if}
            {#if sources.length}
              <p class="sources">
                <span class="muted">{t('shelves.sources')}:</span>
                {#each sources as s (s.url)}<a href={s.url} target="_blank" rel="noopener noreferrer" data-source={s.key}>{t('shelves.src.' + s.key)}<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"></path></svg></a>{/each}
              </p>
            {/if}
          </section>
        {/if}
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
          <div class="cell">
            <button class="item missing" class:open={open?.id === it.missing.id} onclick={() => (open = it.missing)}
              data-missing={it.missing.id} aria-haspopup="dialog">
              <span class="ghost"><Poster title={it.missing} /><span class="badge">{t('shelves.missing')}</span></span>
              <span class="name" dir="auto">{it.missing.title}</span>
              <span class="sub">{it.missing.year || ''}</span>
            </button>
            <button class="copyname" class:done={copiedId === it.missing.id} onclick={() => copyName(it.missing)}
              aria-label={t('shelves.copy-name', { name: it.missing.title })} title={t('shelves.copy-name', { name: it.missing.title })} data-copy-name={it.missing.id}>
              {#if copiedId === it.missing.id}✓{:else}<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="12" height="12" rx="2"></rect><path d="M5 15V5a2 2 0 0 1 2-2h10"></path></svg>{/if}
            </button>
          </div>
        {/if}
      {/each}
    </div>

    {#if open}
      <div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && (open = null)}>
      <div class="details" role="dialog" aria-modal="true" aria-label={t('shelves.details')} data-details={open.id}>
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
            <button class="btn" onclick={() => copyName(open)}>{copiedId === open.id ? '✓ ' + t('shelves.copied') : t('shelves.copy-name-short')}</button>
            <button class="btn" onclick={() => mark(open, false)} disabled={busy}>{t('shelves.dont-want')}</button>
            <button class="btn ghost" onclick={() => (open = null)}>{t('shelves.close')}</button>
          </div>
        </div>
      </div>
      </div>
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
  .namesrow { margin: 10px 0 0; }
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
  .cell { position: relative; min-width: 0; }
  .cell > .item { width: 100%; }
  .copyname {
    position: absolute; top: 8px; inset-inline-end: 8px; width: 36px; height: 36px; border-radius: 10px;
    display: inline-flex; align-items: center; justify-content: center; padding: 0;
    border: 1px solid var(--border); background: var(--bg); color: var(--text); font-weight: 700; cursor: pointer;
    opacity: 0; transition: opacity 0.12s;
  }
  .cell:hover .copyname, .copyname:focus-visible, .copyname.done { opacity: 1; }
  .copyname:hover { color: var(--accent); }
  @media (hover: none) { .copyname { opacity: 0.9; } }
  .backdrop {
    position: fixed; inset: 0; z-index: 50; display: flex; align-items: center; justify-content: center; padding: 16px;
    background: rgba(0, 0, 0, 0.6);
  }
  .details {
    width: min(640px, 100%); max-height: calc(100vh / var(--zoom, 1) - 32px); overflow-y: auto;
    display: flex; flex-wrap: wrap; gap: 20px; padding: 20px; border-radius: 16px;
    background: var(--surface); border: 1px solid var(--border); box-shadow: var(--shadow-pop); animation: pop var(--dur) var(--ease);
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
  .about {
    margin-top: 18px; padding: 16px 18px; border-radius: var(--radius); max-width: 68ch;
    background: var(--surface); border: 1px solid var(--line);
  }
  .about h2 { font-size: 13px; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); margin: 0 0 8px; }
  .about p { margin: 0 0 10px; line-height: 1.55; }
  .about .small { font-size: 13px; }
  .person { display: flex; flex-direction: column; align-items: flex-start; }
  .person .roles { font-weight: 600; }
  .person .bio { white-space: pre-line; color: var(--soft); }
  .person .bio.folded { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 5; line-clamp: 5; overflow: hidden; }
  .person .src { font-size: 13px; color: var(--muted); margin-bottom: 10px; }
  .morebtn { background: none; border: 0; padding: 0; margin: -4px 0 10px; color: var(--accent); font: inherit; font-size: 14px; font-weight: 600; cursor: pointer; min-height: 32px; }
  .sources { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 14px; margin: 0; font-size: 14px; }
  .sources a { display: inline-flex; align-items: center; gap: 4px; color: var(--accent); font-weight: 600; text-decoration: none; }
  .sources a:hover { text-decoration: underline; }
  .sources svg { width: 13px; height: 13px; }
</style>
