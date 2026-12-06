<script>
  import { nameThisPage } from '../lib/pagetitle.svelte.js';
  import Grid from '../components/Grid.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import PersonPaths from '../components/PersonPaths.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router, navigate } from '../lib/router.svelte.js';
  import { src, initials, meta } from '../lib/format.js';
  import { t } from '../lib/i18n.js';

  let { id } = $props();
  let person = $state(null);
  let error = $state('');
  // The page is made anew for each route, so loading once is enough.
  // Their journeys and shelves, under their name.
  let paths = $state(null);
  function load() {
    api.get('/api/people/' + encodeURIComponent(id) + '/links').then((d) => (paths = d)).catch(() => {}); // extra: none on an error
    api.get('/api/people/' + encodeURIComponent(id)).then((p) => {
      person = p;
      nameThisPage(p.name);
    }).catch((e) => (error = e.status === 404 ? t('person.not-found') : e.message));
  }
  load();

  const roleNames = { actor: t('role.actor'), director: t('role.director'), writer: t('role.writer'), producer: t('role.producer') };
  const order = ['actor', 'director', 'writer', 'producer'];
  const roles = $derived(person ? order.filter((r) => person.titles[r]?.length) : []);
  const role = $derived(router.query.get('role') || 'all');
  const sort = $derived(router.query.get('sort') || 'year');

  // One card per title; a title with several roles lists them all.
  const titles = $derived.by(() => {
    if (!person) return [];
    const byId = new Map();
    for (const r of roles) {
      if (role !== 'all' && role !== r) continue;
      for (const ti of person.titles[r]) {
        if (!byId.has(ti.id)) byId.set(ti.id, { ...ti, roles: [] });
        const x = byId.get(ti.id);
        x.roles.push(r === 'actor' && ti.character ? ti.character : roleNames[r]);
      }
    }
    const list = [...byId.values()];
    const cmp = {
      year: (a, b) => (b.year || 0) - (a.year || 0),
      title: (a, b) => a.title.localeCompare(b.title),
      unwatched: (a, b) => Number(a.watched) - Number(b.watched) || (b.year || 0) - (a.year || 0),
    }[sort];
    return list.sort(cmp);
  });

  function setQuery(k, v) {
    const q = router.query;
    q.set(k, v);
    navigate(links.person(id) + '?' + q.toString(), { replace: true });
  }
</script>

<div class="page">
  {#if person}
    <section class="top">
      <div class="photo">
        {#if person.photo}<img src={src(person.photo, 400)} alt="" />{:else}<span>{initials(person.name)}</span>{/if}
      </div>
      <div class="info">
        <span class="kicker">{roles.map((r) => roleNames[r].toUpperCase()).join(' · ')}</span>
        <h1>{person.name}</h1>
        {#if person.bio}<p class="bio" dir="auto">{person.bio}</p>{/if}
        {#if person.bio && person.bio_source}<a class="src" href={person.bio_source} target="_blank" rel="noopener noreferrer" data-bio-source>{t('bio.from-wikipedia')}</a>{/if}
        <PersonPaths data={paths} />
      </div>
    </section>
    <section class="titles">
      <div class="bar-row">
        <h2>{t('library.in')} · {titles.length}</h2>
        {#if roles.length > 1}
          <div class="pills" role="group" aria-label={t('person.role')}>
            <button class="pill" aria-pressed={role === 'all'} onclick={() => setQuery('role', 'all')}>{t('person.all')}</button>
            {#each roles as r}
              <button class="pill" aria-pressed={role === r} onclick={() => setQuery('role', r)}>{roleNames[r]}</button>
            {/each}
          </div>
        {/if}
        <div class="grow"></div>
        <label class="sort">{t('browse.sort')}
          <select class="select" value={sort} onchange={(e) => setQuery('sort', e.currentTarget.value)}>
            <option value="year">{t('browse.by-year')}</option>
            <option value="title">{t('browse.sort-title')}</option>
            <option value="unwatched">{t('person.unwatched-first')}</option>
          </select>
        </label>
      </div>
      <Grid min={176}>
        {#each titles as x (x.id)}
          <TitleCard title={x} sub={meta(x.roles.join(' · '), x.year)} note={x.watched ? t('status.watched') : ''} showProgress />
        {/each}
      </Grid>
    </section>
  {:else if error}
    <h1>{t('not-found')}</h1><p class="muted" role="alert">{error}</p>
  {:else}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {/if}
</div>

<style>
  .top { display: flex; flex-wrap: wrap; gap: 40px; align-items: flex-start; }
  .photo {
    flex: 0 0 200px; height: 250px; border-radius: 14px; background: var(--surface-2); overflow: hidden;
    display: flex; align-items: center; justify-content: center; font-family: var(--display); font-size: 56px; color: #6a6e7a;
  }
  .photo img { width: 100%; height: 100%; object-fit: cover; }
  .info { flex: 999 1 480px; min-width: 0; display: flex; flex-direction: column; gap: 12px; }
  .kicker { font-size: 13px; font-weight: 600; letter-spacing: 0.08em; color: var(--muted); }
  h1 { font-size: clamp(32px, 4vw, 48px); font-weight: 700; }
  .src { align-self: flex-start; font-size: 13px; color: var(--muted); text-decoration: underline; text-underline-offset: 3px; }
  .src:hover { color: var(--accent); }
  .bio { margin: 0; max-width: 720px; font-size: 16px; line-height: 1.6; color: var(--soft); white-space: pre-line; }
  .titles { margin-top: 40px; }
  .bar-row { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin-bottom: 20px; }
  h2 { font-size: 22px; margin-inline-end: 8px; }
  .pills { display: flex; flex-wrap: wrap; gap: 8px; }
  .grow { flex: 1; }
  .sort { display: flex; align-items: center; gap: 8px; font-size: 14px; color: var(--muted); }
  .sort select { color: var(--text); }
  @media (max-width: 720px) {
    .top { gap: 20px; }
    .photo { flex-basis: 120px; height: 150px; font-size: 36px; }
  }
</style>
