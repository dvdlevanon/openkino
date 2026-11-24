<script>
  import Grid from '../components/Grid.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router, navigate } from '../lib/router.svelte.js';
  import { languageName } from '../lib/catalog.js';
  import { meta, src, initials } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import { genreName as wordGenre, kindName } from '../lib/words.js';

  // Every filter lives in the URL, so a view can be bookmarked and Back works.
  const q = router.query;
  const f = {
    kind: q.get('kind') || '',
    genre: q.get('genre') || '',
    decade: q.get('decade') || '',
    year: q.get('year') || '',
    status: q.get('status') || '',
    sublang: q.get('sublang') || '',
    person: q.get('person') || '',
    company: q.get('company') || '',
    sort: q.get('sort') || 'title',
    page: Number(q.get('page')) || 1,
  };
  let by = $state(q.get('by') || (f.person ? 'person' : f.company ? 'company' : f.decade || f.year ? 'year' : 'genre'));

  function set(changes) {
    const next = router.query;
    for (const [k, v] of Object.entries(changes)) {
      if (v === '' || v === null || v === undefined) next.delete(k);
      else next.set(k, String(v));
    }
    if (!('page' in changes)) next.delete('page');
    const s = next.toString();
    navigate('/browse' + (s ? '?' + s : ''), { replace: true });
  }

  let page = $state(null);
  let error = $state('');
  const params = new URLSearchParams();
  for (const k of ['kind', 'genre', 'decade', 'year', 'status', 'sublang', 'person', 'company', 'sort', 'page']) {
    if (f[k] && !(k === 'page' && f[k] === 1)) params.set(k, f[k]);
  }
  api.get('/api/titles?' + params.toString()).then((p) => (page = p)).catch((e) => (error = e.message));

  let genres = $state([]);
  api.get('/api/genres').then((g) => (genres = g)).catch(() => {});
  let langs = $state([]);
  api.get('/api/languages').then((l) => (langs = l.subtitles)).catch(() => {});
  let personName = $state('');
  let companyName = $state('');
  if (f.person) api.get('/api/people/' + encodeURIComponent(f.person)).then((p) => (personName = p.name)).catch(() => (personName = f.person));
  if (f.company) api.get('/api/companies/' + encodeURIComponent(f.company)).then((c) => (companyName = c.name)).catch(() => (companyName = f.company));

  // Decades from this one back to the 1920s.
  const thisYear = new Date().getFullYear();
  const decades = [];
  for (let d = Math.floor(thisYear / 10) * 10; d >= 1920; d -= 10) decades.push(d);

  // Find a person or a company to browse by.
  let find = $state('');
  let found = $state(null);
  let timer;
  function search() {
    clearTimeout(timer);
    timer = setTimeout(async () => {
      if (!find.trim()) return (found = null);
      try {
        found = await api.get('/api/search?q=' + encodeURIComponent(find.trim()));
      } catch {
        found = null;
      }
    }, 200);
  }

  const genreName = $derived(f.genre ? wordGenre(f.genre, genres.find((g) => g.id === f.genre)?.name || f.genre) : '');
  const heading = $derived(
    [
      f.kind === 'movie' ? t('nav.movies') : f.kind === 'series' ? t('nav.series') : '',
      f.genre && genreName,
      f.year || (f.decade && t('browse.decade', { d: f.decade })),
      f.person && (personName ? t('browse.with', { name: personName }) : ''),
      f.company && (companyName ? t('browse.from', { name: companyName }) : ''),
    ].filter(Boolean).join(' · ') || t('browse.everything'),
  );
  const pages = $derived(page ? Math.max(1, Math.ceil(page.total / page.page_size)) : 1);
</script>

<div class="page">
  <div class="by" role="group" aria-label={t('browse.by')}>
    <span class="muted">{t('browse.by')}</span>
    {#each [['genre', t('browse.by-genre')], ['year', t('browse.by-year')], ['person', t('browse.by-person')], ['company', t('browse.by-company')]] as [k, label]}
      <button class="pill" aria-pressed={by === k} onclick={() => (by = k)}>{label}</button>
    {/each}
  </div>
  <div class="sub">
    {#if by === 'genre'}
      <button class="chip" aria-pressed={!f.genre} onclick={() => set({ genre: '' })}>{t('browse.all-genres')}</button>
      {#each genres as g (g.id)}
        <button class="chip" aria-pressed={f.genre === g.id} onclick={() => set({ genre: g.id })}>{wordGenre(g.id, g.name)} <span class="muted">{g.count}</span></button>
      {/each}
    {:else if by === 'year'}
      <button class="chip" aria-pressed={!f.decade && !f.year} onclick={() => set({ decade: '', year: '' })}>{t('browse.any-year')}</button>
      {#each decades as d}
        <button class="chip" aria-pressed={f.decade === String(d)} onclick={() => set({ decade: d, year: '' })}>{t('browse.decade', { d })}</button>
      {/each}
      <label class="year">{t('browse.by-year')}
        <input type="number" min="1900" max={thisYear + 1} value={f.year} placeholder={t('browse.year-example')}
          onchange={(e) => set({ year: e.currentTarget.value, decade: '' })} />
      </label>
    {:else}
      <label class="find">
        <span class="visually-hidden">{by === 'person' ? t('browse.find-person') : t('browse.find-company')}</span>
        <input type="search" bind:value={find} oninput={search} placeholder={by === 'person' ? t('browse.find-person-hint') : t('browse.find-company')} />
      </label>
      {#if found}
        {#each by === 'person' ? found.people : found.companies as x (x.id)}
          <button class="chip" onclick={() => set(by === 'person' ? { person: x.id, by: 'person' } : { company: x.id, by: 'company' })}>
            {#if x.photo || x.logo}<img src={src(x.photo || x.logo, 200)} alt="" />{:else}<span class="ini">{initials(x.name)}</span>{/if}
            {x.name}
          </button>
        {:else}
          <span class="muted">{t('browse.no-match')}</span>
        {/each}
      {/if}
    {/if}
  </div>

  <div class="layout">
    <aside aria-label={t('browse.filters')}>
      <fieldset>
        <legend>{t('browse.type')}</legend>
        {#each [['', t('browse.movies-and-series')], ['movie', t('nav.movies')], ['series', t('nav.series')]] as [v, label]}
          <label><input type="radio" name="kind" checked={f.kind === v} onchange={() => set({ kind: v })} />{label}</label>
        {/each}
      </fieldset>
      <fieldset>
        <legend>{t('browse.status')}</legend>
        {#each [['', t('browse.everything')], ['unwatched', t('browse.unwatched')], ['in-progress', t('browse.in-progress')], ['watched', t('status.watched')]] as [v, label]}
          <label><input type="radio" name="status" checked={f.status === v} onchange={() => set({ status: v })} />{label}</label>
        {/each}
      </fieldset>
      {#if langs.length}
        <fieldset>
          <legend>{t('browse.has-subtitles')}</legend>
          <label><input type="radio" name="sublang" checked={!f.sublang} onchange={() => set({ sublang: '' })} />{t('browse.any-language')}</label>
          {#each langs as l}
            <label><input type="radio" name="sublang" checked={f.sublang === l} onchange={() => set({ sublang: l })} />{languageName(l)}</label>
          {/each}
        </fieldset>
      {/if}
    </aside>

    <section class="results">
      <div class="head">
        <h1>{heading}</h1>
        {#if page}<span class="muted">{t('browse.count', { n: page.total })}</span>{/if}
        <div class="grow"></div>
        <label class="sort">{t('browse.sort')}
          <select class="select" value={f.sort} onchange={(e) => set({ sort: e.currentTarget.value })}>
            <option value="title">{t('browse.sort-title')}</option>
            <option value="-year">{t('browse.sort-newest')}</option>
            <option value="year">{t('browse.sort-oldest')}</option>
            <option value="added">{t('row.recently-added.label')}</option>
          </select>
        </label>
      </div>
      {#if f.person || f.company || f.genre || f.decade || f.year || f.kind || f.status || f.sublang}
        <div class="active">
          {#if f.person}<button class="chip on" onclick={() => set({ person: '' })} aria-label={t('browse.remove-filter', { name: personName })}>{personName || '…'} ✕</button>{/if}
          {#if f.company}<button class="chip on" onclick={() => set({ company: '' })} aria-label={t('browse.remove-filter', { name: companyName })}>{companyName || '…'} ✕</button>{/if}
          <button class="chip" onclick={() => navigate('/browse', { replace: true })}>{t('browse.clear')}</button>
        </div>
      {/if}
      {#if error}
        <p class="error" role="alert">{error}</p>
      {:else if !page}
        <p class="muted" aria-busy="true">{t('loading')}</p>
      {:else if !page.items.length}
        <p class="muted">{t('browse.nothing')}</p>
      {:else}
        <Grid>
          {#each page.items as x (x.id)}
            <TitleCard title={x} sub={meta(x.year, kindName(x.kind))} note={x.watched ? t('status.watched') : ''} showProgress />
          {/each}
        </Grid>
        {#if pages > 1}
          <nav class="pager" aria-label={t('browse.pages')}>
            <button class="btn" disabled={f.page <= 1} onclick={() => set({ page: f.page - 1 })}>{t('browse.previous')}</button>
            <span class="muted">{t('browse.page', { n: f.page, of: pages })}</span>
            <button class="btn" disabled={f.page >= pages} onclick={() => set({ page: f.page + 1 })}>{t('browse.next')}</button>
          </nav>
        {/if}
      {/if}
    </section>
  </div>
</div>

<style>
  .by, .sub { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .by > span { margin-inline-end: 8px; font-size: 14px; }
  .sub { margin-top: 16px; min-height: 44px; }
  .chip {
    display: inline-flex; align-items: center; gap: 8px; min-height: 44px; padding: 0 14px; border-radius: 8px;
    border: 1px solid var(--border); background: var(--surface); font-size: 14px;
  }
  .chip:hover { background: var(--surface-2); }
  .chip[aria-pressed='true'], .chip.on { border-color: var(--accent); }
  .chip img, .chip .ini {
    width: 28px; height: 28px; border-radius: 6px; object-fit: cover; background: var(--surface-2);
    display: inline-flex; align-items: center; justify-content: center; font-size: 11px;
  }
  .year { display: inline-flex; align-items: center; gap: 8px; margin-inline-start: 8px; font-size: 14px; color: var(--muted); }
  .year input, .find input {
    min-height: 44px; padding: 0 12px; border-radius: 8px; border: 1px solid var(--border); background: var(--surface); color: var(--text);
  }
  .year input { width: 110px; }
  .find input { width: 320px; max-width: 100%; }
  .layout { display: flex; flex-wrap: wrap; gap: 40px; margin-top: 28px; }
  aside { flex: 1 1 200px; display: flex; flex-direction: column; gap: 24px; font-size: 14px; }
  fieldset { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }
  legend { font-weight: 600; margin-bottom: 8px; }
  fieldset label { display: flex; align-items: center; gap: 10px; min-height: 36px; cursor: pointer; }
  fieldset input { width: 18px; height: 18px; accent-color: var(--accent); margin: 0; }
  .results { flex: 999 1 640px; min-width: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 12px; margin-bottom: 16px; }
  h1 { font-size: 28px; }
  .grow { flex: 1; }
  .sort { display: flex; align-items: center; gap: 8px; font-size: 14px; color: var(--muted); }
  .sort select { color: var(--text); }
  .active { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 20px; }
  .pager { display: flex; align-items: center; justify-content: center; gap: 16px; margin-top: 32px; }
  @media (max-width: 720px) {
    .layout { gap: 20px; }
    aside { flex-direction: row; flex-wrap: wrap; gap: 16px 28px; }
  }
</style>
