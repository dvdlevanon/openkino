<script>
  import Grid from '../components/Grid.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router, navigate } from '../lib/router.svelte.js';
  import { src, initials, meta } from '../lib/format.js';

  let { id } = $props();
  let person = $state(null);
  let error = $state('');
  // The page is made anew for each route, so loading once is enough.
  function load() {
    api.get('/api/people/' + encodeURIComponent(id)).then((p) => {
      person = p;
      document.title = p.name + ' · openkino';
    }).catch((e) => (error = e.status === 404 ? 'This person is not in the library.' : e.message));
  }
  load();

  const roleNames = { actor: 'Actor', director: 'Director', writer: 'Writer', producer: 'Producer' };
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
      for (const t of person.titles[r]) {
        if (!byId.has(t.id)) byId.set(t.id, { ...t, roles: [] });
        const x = byId.get(t.id);
        x.roles.push(r === 'actor' && t.character ? t.character : roleNames[r]);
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
      </div>
    </section>
    <section class="titles">
      <div class="bar-row">
        <h2>In your library · {titles.length}</h2>
        {#if roles.length > 1}
          <div class="pills" role="group" aria-label="Role">
            <button class="pill" aria-pressed={role === 'all'} onclick={() => setQuery('role', 'all')}>All</button>
            {#each roles as r}
              <button class="pill" aria-pressed={role === r} onclick={() => setQuery('role', r)}>{roleNames[r]}</button>
            {/each}
          </div>
        {/if}
        <div class="grow"></div>
        <label class="sort">Sort
          <select class="select" value={sort} onchange={(e) => setQuery('sort', e.currentTarget.value)}>
            <option value="year">Year</option>
            <option value="title">Title</option>
            <option value="unwatched">Unwatched first</option>
          </select>
        </label>
      </div>
      <Grid min={176}>
        {#each titles as t (t.id)}
          <TitleCard title={t} sub={meta(t.roles.join(' · '), t.year)} note={t.watched ? 'Watched' : ''} showProgress />
        {/each}
      </Grid>
    </section>
  {:else if error}
    <h1>Not found</h1><p class="muted" role="alert">{error}</p>
  {:else}
    <p class="muted" aria-busy="true">Loading…</p>
  {/if}
</div>

<style>
  .top { display: flex; flex-wrap: wrap; gap: 40px; align-items: flex-end; }
  .photo {
    flex: 0 0 200px; height: 250px; border-radius: 14px; background: var(--surface-2); overflow: hidden;
    display: flex; align-items: center; justify-content: center; font-family: var(--display); font-size: 56px; color: #6a6e7a;
  }
  .photo img { width: 100%; height: 100%; object-fit: cover; }
  .info { flex: 999 1 480px; min-width: 0; display: flex; flex-direction: column; gap: 12px; }
  .kicker { font-size: 13px; font-weight: 600; letter-spacing: 0.08em; color: var(--muted); }
  h1 { font-size: clamp(32px, 4vw, 48px); font-weight: 700; }
  .bio { margin: 0; max-width: 720px; font-size: 16px; line-height: 1.6; color: var(--soft); white-space: pre-line; }
  .titles { margin-top: 40px; }
  .bar-row { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin-bottom: 20px; }
  h2 { font-size: 22px; margin-right: 8px; }
  .pills { display: flex; flex-wrap: wrap; gap: 8px; }
  .grow { flex: 1; }
  .sort { display: flex; align-items: center; gap: 8px; font-size: 14px; color: var(--muted); }
  .sort select { color: var(--text); }
  @media (max-width: 720px) {
    .top { gap: 20px; }
    .photo { flex-basis: 120px; height: 150px; font-size: 36px; }
  }
</style>
