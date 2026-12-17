<script>
  import { nameThisPage } from '../lib/pagetitle.svelte.js';
  // Browse: conditions (genres, decades, years, people, companies), each
  // on or off, joined all with AND or all with OR; type, status and
  // subtitles narrow whatever they find. Everything lives in the URL, so a
  // view can be bookmarked and Back works. The page is not remounted when
  // the URL changes (App), so the pickers keep their place.
  import Empty from '../components/Empty.svelte';
  import Grid from '../components/Grid.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import Picker from '../components/Picker.svelte';
  import { api } from '../lib/api.js';
  import { router, navigate } from '../lib/router.svelte.js';
  import { languageName } from '../lib/catalog.js';
  import { meta, src, initials } from '../lib/format.js';
  import { read, write, apiParams, flip, switched, has, key } from '../lib/browse.js';
  import { t } from '../lib/i18n.js';
  import { typing } from '../lib/osk.svelte.js';
  import { session } from '../lib/profile.svelte.js';
  import { genreName as wordGenre, kindName } from '../lib/words.js';

  const q = $derived(router.query);
  const st = $derived(read(q));
  const f = $derived({
    kind: q.get('kind') || '',
    status: q.get('status') || '',
    sublang: q.get('sublang') || '',
    rating: q.get('rating') || '',
    sort: q.get('sort') || 'title',
    page: Number(q.get('page')) || 1,
  });

  function go(next) {
    const s = next.toString();
    navigate('/browse' + (s ? '?' + s : ''), { replace: true });
  }
  // set changes plain parameters (type, status, subtitles, rating, sort, page).
  function set(changes) {
    const next = router.query;
    for (const [k, v] of Object.entries(changes)) {
      if (v === '' || v === null || v === undefined) next.delete(k);
      else next.set(k, String(v));
    }
    if (!('page' in changes)) next.delete('page');
    go(next);
  }
  // toPage goes to another page of results, from its top: the buttons
  // are at the bottom, and the path stays the same, so the router keeps
  // the scroll.
  function toPage(n) {
    set({ page: n > 1 ? n : '' });
    window.scrollTo(0, 0);
  }
  // setConds saves the conditions and the match; back to the first page.
  function setConds(conds, match = st.match) {
    const next = write(router.query, conds, match);
    next.delete('page');
    go(next);
  }

  // The titles, again whenever the query changes; the old page stays
  // until the new one is in.
  const query = $derived.by(() => {
    const p = apiParams(st.conds, st.match);
    for (const k of ['kind', 'status', 'sublang', 'rating', 'sort']) if (f[k]) p.set(k, f[k]);
    if (f.page > 1) p.set('page', f.page);
    return p.toString();
  });
  let page = $state(null);
  let loading = $state(true);
  let error = $state('');
  $effect(() => {
    const want = query;
    loading = true;
    api.get('/api/titles?' + want)
      .then((p) => { if (want === query) { page = p; error = ''; loading = false; } })
      .catch((e) => { if (want === query) { error = e.message; loading = false; } });
  });

  let genres = $state([]);
  api.get('/api/genres').then((g) => (genres = g)).catch(() => {});
  let langs = $state([]);
  api.get('/api/languages').then((l) => (langs = l.subtitles)).catch(() => {});

  // Names and pictures of the people and companies in the conditions:
  // from the pickers, else asked once.
  let names = $state({});
  function remember(field, x) {
    names[field + ':' + x.id] = { name: x.name, image: x.image };
  }
  $effect(() => {
    for (const c of st.conds) {
      const k = key(c);
      if ((c.field !== 'person' && c.field !== 'company') || names[k]) continue;
      names[k] = { name: '…' };
      const url = c.field === 'person' ? '/api/people/' : '/api/companies/';
      api.get(url + encodeURIComponent(c.value))
        .then((x) => (names[k] = { name: x.name, image: c.field === 'person' ? x.photo : x.logo }))
        .catch(() => (names[k] = { name: c.value }));
    }
  });

  function label(c) {
    switch (c.field) {
      case 'genre': return wordGenre(c.value, genres.find((g) => g.id === c.value)?.name || c.value);
      case 'decade': return t('browse.decade', { d: c.value });
      case 'year': return c.value;
      default: return names[key(c)]?.name || '…';
    }
  }

  // Decades from this one back to the 1920s.
  const thisYear = new Date().getFullYear();
  const decades = [];
  for (let d = Math.floor(thisYear / 10) * 10; d >= 1920; d -= 10) decades.push(d);

  // What to add a condition from. Genres are open on a bare Browse; with
  // conditions already (a link, a bookmark) it starts closed, so the
  // results come first. A click on the open tab closes it.
  const tabs = [['genre', 'browse.by-genre'], ['year', 'browse.by-year'], ['person', 'browse.by-person'], ['company', 'browse.by-company']];
  let by = $state(read(router.query).conds.length ? '' : 'genre');

  const roles = ['actor', 'director', 'writer', 'producer'];
  let role = $state('actor');
  let people = $state({});
  let companies = $state(null);
  $effect(() => {
    if (by !== 'person' || people[role]) return;
    const r = role;
    api.get('/api/people?role=' + r)
      .then((x) => (people[r] = x.people.map((p) => ({ id: p.id, name: p.name, image: p.photo, titles: p.titles }))))
      .catch(() => {});
  });
  $effect(() => {
    if (by !== 'company' || companies) return;
    api.get('/api/companies')
      .then((x) => (companies = x.companies.map((c) => ({ id: c.id, name: c.name, image: c.logo, titles: c.titles }))))
      .catch(() => {});
  });
  function pick(field, x) {
    remember(field, x);
    setConds(flip(st.conds, field, x.id));
  }

  const on = $derived(st.conds.filter((c) => c.on));
  const joiner = $derived(st.match === 'any' ? t('browse.or') : t('browse.and'));
  const heading = $derived(
    [
      f.kind === 'movie' ? t('nav.movies') : f.kind === 'series' ? t('nav.series') : '',
      on.map(label).join(` ${joiner} `),
    ].filter(Boolean).join(' · ') || t('browse.everything'),
  );
  $effect(() => nameThisPage(heading));
  const pages = $derived(page ? Math.max(1, Math.ceil(page.total / page.page_size)) : 1);
  const fieldName = { genre: 'browse.by-genre', decade: 'browse.decade-field', year: 'browse.by-year', person: 'browse.person-field', company: 'browse.by-company' };
</script>

<div class="page">
  <!-- The conditions in force: each on or off, removable, joined by AND or OR. -->
  {#if st.conds.length}
    <section class="active" aria-label={t('browse.active')}>
      {#if st.conds.length > 1}
        <div class="match" role="radiogroup" aria-label={t('browse.match')}>
          <button role="radio" aria-checked={st.match === 'all'} data-match="all" onclick={() => setConds(st.conds, 'all')}>
            {t('browse.match-all')}
          </button>
          <button role="radio" aria-checked={st.match === 'any'} data-match="any" onclick={() => setConds(st.conds, 'any')}>
            {t('browse.match-any')}
          </button>
        </div>
      {/if}
      <div class="conds">
        {#each st.conds as c, i (key(c))}
          {#if i > 0}
            <button class="join" onclick={() => setConds(st.conds, st.match === 'any' ? 'all' : 'any')}
              title={t('browse.join-flip')} aria-label={t('browse.join-flip')}>{joiner}</button>
          {/if}
          <span class="cond" class:off={!c.on} data-cond={key(c)}>
            <button class="toggle" role="switch" aria-checked={c.on} onclick={() => setConds(switched(st.conds, i))}
              title={c.on ? t('browse.turn-off') : t('browse.turn-on')}>
              <span class="check" aria-hidden="true">{c.on ? '✓' : ''}</span>
              {#if c.field === 'person' || c.field === 'company'}
                {@const x = names[key(c)]}
                {#if x?.image}<img class:logo={c.field === 'company'} src={src(x.image, 200)} alt="" />{:else}<span class="ini">{initials(label(c))}</span>{/if}
              {/if}
              <span class="what"><span class="field">{t(fieldName[c.field])}</span><bdi>{label(c)}</bdi></span>
            </button>
            <button class="x" onclick={() => setConds(st.conds.filter((_, j) => j !== i))}
              aria-label={t('browse.remove-filter', { name: label(c) })} title={t('browse.remove-filter', { name: label(c) })}>✕</button>
          </span>
        {/each}
        <button class="clear" onclick={() => navigate('/browse', { replace: true })}>{t('browse.clear')}</button>
        {#if page}<span class="total" aria-live="polite">{t('browse.count', { n: page.total })}</span>{/if}
      </div>
    </section>
  {/if}

  <!-- Where conditions come from. -->
  <div class="by" role="tablist" aria-label={t('browse.add')}>
    <span class="muted">{t('browse.add')}</span>
    {#each tabs as [k, label] (k)}
      <button class="pill" role="tab" aria-selected={by === k} onclick={() => (by = by === k ? '' : k)}>{t(label)}</button>
    {/each}
  </div>
  <div class="sub" class:closed={!by}>
    {#if by === 'genre'}
      {#each genres as g (g.id)}
        <button class="chip" aria-pressed={has(st.conds, 'genre', g.id)} onclick={() => setConds(flip(st.conds, 'genre', g.id))}>
          {wordGenre(g.id, g.name)} <span class="muted">{g.count}</span>
        </button>
      {/each}
    {:else if by === 'year'}
      {#each decades as d (d)}
        <button class="chip" aria-pressed={has(st.conds, 'decade', d)} onclick={() => setConds(flip(st.conds, 'decade', d))}>{t('browse.decade', { d })}</button>
      {/each}
      <label class="year">{t('browse.by-year')}
        <input type="number" use:typing min="1900" max={thisYear + 1} placeholder={t('browse.year-example')}
          onchange={(e) => {
            const y = e.currentTarget.value;
            e.currentTarget.value = '';
            if (y && !has(st.conds, 'year', y)) setConds(flip(st.conds, 'year', y));
          }} />
      </label>
    {:else if by === 'person'}
      <div class="roles">
        {#each roles as r (r)}
          <button class="chip" aria-pressed={role === r} onclick={() => (role = r)}>{t('people.role.' + r)}</button>
        {/each}
      </div>
      {#key role}
        <Picker items={people[role] || null} picked={(id) => has(st.conds, 'person', id)} onpick={(x) => pick('person', x)}
          placeholder={t('browse.find-person-hint')} />
      {/key}
    {:else if by === 'company'}
      <Picker items={companies} logos picked={(id) => has(st.conds, 'company', id)} onpick={(x) => pick('company', x)}
        placeholder={t('browse.find-company')} />
    {/if}
  </div>

  <div class="layout">
    <aside aria-label={t('browse.filters')}>
      {#if st.match === 'any' && st.conds.length > 1}<p class="muted note">{t('browse.narrow')}</p>{/if}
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
      {#if session.profile?.keep_history}
        <fieldset data-filter="rating">
          <legend>{t('browse.rating')}</legend>
          {#each [['', t('browse.rating-any')], ['9', t('browse.rating-min', { n: 9 })], ['8', t('browse.rating-min', { n: 8 })], ['7', t('browse.rating-min', { n: 7 })], ['5', t('browse.rating-min', { n: 5 })], ['none', t('browse.rating-none')]] as [v, label]}
            <label><input type="radio" name="rating" value={v} checked={f.rating === v} onchange={() => set({ rating: v })} />{label}</label>
          {/each}
        </fieldset>
      {/if}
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

    <section class="results" aria-busy={loading}>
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
            {#if session.profile?.keep_history}<option value="-rating">{t('browse.sort-rating')}</option>{/if}
          </select>
        </label>
      </div>
      {#if error}
        <p class="error" role="alert">{error}</p>
      {:else if !page}
        <p class="muted" aria-busy="true">{t('loading')}</p>
      {:else if !page.items.length}
        <Empty icon="search" title={t('browse.nothing')} hint={t('browse.nothing-hint')} />
      {:else}
        <Grid>
          {#each page.items as x (x.id)}
            <TitleCard title={x} sub={meta(x.year, kindName(x.kind))} note={[x.my_rating ? '★ ' + t('rate.of-ten', { n: x.my_rating }) : '', x.watched ? t('status.watched') : ''].filter(Boolean).join(' · ')} showProgress />
          {/each}
        </Grid>
        {#if pages > 1}
          <nav class="pager" aria-label={t('browse.pages')}>
            <button class="btn" disabled={f.page <= 1} onclick={() => toPage(f.page - 1)}>{t('browse.previous')}</button>
            <span class="muted">{t('browse.page', { n: f.page, of: pages })}</span>
            <button class="btn" disabled={f.page >= pages} onclick={() => toPage(f.page + 1)}>{t('browse.next')}</button>
          </nav>
        {/if}
      {/if}
    </section>
  </div>
</div>

<style>
  .active {
    display: flex; flex-direction: column; gap: 12px; margin-bottom: 24px; padding: 14px 16px;
    border: 1px solid var(--border); border-radius: 14px; background: var(--surface);
  }
  .match { display: inline-flex; align-self: flex-start; padding: 3px; border-radius: 10px; background: var(--bg); border: 1px solid var(--border); }
  .match button {
    min-height: 38px; padding: 0 14px; border: 0; border-radius: 8px; background: transparent; color: var(--muted);
    font-size: 13px; font-weight: 600;
  }
  .match button[aria-checked='true'] { background: var(--accent); color: var(--on-accent); }
  .conds { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .cond {
    display: inline-flex; align-items: stretch; border-radius: 10px; border: 1px solid var(--accent);
    background: color-mix(in srgb, var(--accent) 12%, var(--surface)); overflow: hidden;
  }
  .cond.off { border-color: var(--border); background: var(--surface); opacity: 0.65; }
  .cond.off .what bdi { text-decoration: line-through; }
  .toggle {
    display: inline-flex; align-items: center; gap: 8px; min-height: 44px; padding: 0 10px; border: 0;
    background: transparent; color: var(--text); font-size: 14px; text-align: start;
  }
  .check {
    width: 20px; height: 20px; flex: 0 0 auto; border-radius: 5px; border: 2px solid var(--accent);
    display: inline-flex; align-items: center; justify-content: center; font-size: 13px; font-weight: 700;
    background: var(--accent); color: var(--on-accent);
  }
  .off .check { background: transparent; border-color: var(--muted); }
  .toggle img, .toggle .ini {
    width: 30px; height: 30px; border-radius: 6px; object-fit: cover; background: var(--surface-2);
    display: inline-flex; align-items: center; justify-content: center; font-size: 11px; flex: 0 0 auto;
  }
  .toggle img.logo { width: 48px; object-fit: contain; background: #ececef; padding: 3px; }
  .what { display: flex; flex-direction: column; line-height: 1.15; }
  .field { font-size: 11px; color: var(--muted); }
  .x {
    min-width: 40px; border: 0; border-inline-start: 1px solid var(--border); background: transparent; color: var(--muted); font-size: 14px;
  }
  .x:hover { color: var(--bad); background: var(--surface-2); }
  .join {
    min-height: 32px; padding: 0 10px; border-radius: 999px; border: 1px dashed var(--accent); background: transparent;
    color: var(--accent); font-size: 12px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em;
  }
  .join:hover { background: var(--surface-2); }
  .clear { min-height: 44px; padding: 0 12px; border: 0; background: transparent; color: var(--muted); font-size: 14px; text-decoration: underline; }
  .clear:hover { color: var(--text); }
  .total { margin-inline-start: auto; font-size: 14px; font-weight: 700; color: var(--accent); }
  .sub.closed { display: none; }
  .by, .sub, .roles { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .by > span { margin-inline-end: 8px; font-size: 14px; }
  .by .pill[aria-selected='true'] { background: var(--accent); border-color: var(--accent); color: var(--on-accent); }
  .sub { margin-top: 16px; min-height: 44px; }
  .chip {
    display: inline-flex; align-items: center; gap: 8px; min-height: 44px; padding: 0 14px; border-radius: 8px;
    border: 1px solid var(--border); background: var(--surface); font-size: 14px;
  }
  .chip:hover { background: var(--surface-2); }
  .chip[aria-pressed='true'] { border-color: var(--accent); color: var(--accent); }
  .year { display: inline-flex; align-items: center; gap: 8px; margin-inline-start: 8px; font-size: 14px; color: var(--muted); }
  .year input {
    min-height: 44px; width: 110px; padding: 0 12px; border-radius: 8px; border: 1px solid var(--border); background: var(--surface); color: var(--text);
  }
  .layout { display: flex; flex-wrap: wrap; gap: 40px; margin-top: 28px; }
  aside { flex: 1 1 200px; display: flex; flex-direction: column; gap: 24px; font-size: 14px; }
  .note { margin: 0; font-size: 12px; }
  fieldset { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }
  legend { font-weight: 600; margin-bottom: 8px; }
  fieldset label { display: flex; align-items: center; gap: 10px; min-height: 36px; cursor: pointer; }
  fieldset input { width: 18px; height: 18px; accent-color: var(--accent); margin: 0; }
  .results { flex: 999 1 640px; min-width: 0; }
  .results[aria-busy='true'] :global(.grid) { opacity: 0.6; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 12px; margin-bottom: 16px; }
  h1 { font-size: 28px; }
  .grow { flex: 1; }
  .sort { display: flex; align-items: center; gap: 8px; font-size: 14px; color: var(--muted); }
  .sort select { color: var(--text); }
  .pager { display: flex; align-items: center; justify-content: center; gap: 16px; margin-top: 32px; }
  @media (max-width: 720px) {
    .layout { gap: 20px; }
    aside { flex-direction: row; flex-wrap: wrap; gap: 16px 28px; }
    .note { flex-basis: 100%; }
  }
</style>
