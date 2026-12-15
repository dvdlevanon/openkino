<script>
  import TitleCard from '../components/TitleCard.svelte';
  import Row from '../components/Row.svelte';
  import RemoveButton from '../components/RemoveButton.svelte';
  import { api } from '../lib/api.js';
  import { links, query } from '../lib/paths.js';
  import { navigate } from '../lib/router.svelte.js';
  import { session, shuffle } from '../lib/profile.svelte.js';
  import { marks, setLater } from '../lib/later.svelte.js';
  import { meta, left, greeting } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import { rowLabel, rowReason, itemReason, genreName, kindName, episodeName } from '../lib/words.js';

  // The rows come in the order of the profile's home seed; a shuffle (the
  // top bar's button) changes the seed and they load again.
  let home = $state(null);
  let error = $state('');
  let loads = 0;
  const seed = $derived(session.profile?.home_seed ?? 0);
  $effect(() => {
    void seed; // a new seed: load again
    const n = ++loads;
    api.get('/api/home').then((h) => n === loads && (home = h)).catch((e) => n === loads && (error = e.message));
  });

  const rows = $derived(home?.rows.filter((r) => r.kind !== 'surprise') ?? []);

  // The genres one is likeliest to want: those with the most titles.
  const topGenres = $derived(home?.genres.toSorted((a, b) => b.count - a.count).slice(0, 6) ?? []);

  // "Surprise me": a random unwatched title, optionally narrowed first; its
  // own seed, so each click picks again.
  let kind = $state('');
  let genre = $state('');
  let surpriseNote = $state('');
  async function surprise() {
    surpriseNote = '';
    try {
      const seed = String(Math.floor(Math.random() * 2 ** 53));
      const h = await api.get('/api/home' + query({ surprise_kind: kind, surprise_genre: genre, seed }));
      const pick = h.rows.find((r) => r.kind === 'surprise')?.items[0];
      if (pick) navigate(links.title(pick.title.id));
      else surpriseNote = t('home.surprise-none');
    } catch (e) {
      surpriseNote = e.message;
    }
  }
  const toggle = (cur, v) => (cur === v ? '' : v);

  // Off Continue watching (opened only to look, or given up): the server
  // forgets the position; the card leaves at once.
  async function remove(c) {
    home.continue = home.continue.filter((x) => x.video_id !== c.video_id);
    await api.del('/api/progress/' + encodeURIComponent(c.video_id)).catch(() => {});
  }

  // Watch later: what is added or taken off on this page shows in its row.
  let seen = marks.changes;
  $effect(() => {
    if (marks.changes === seen || !home) return;
    seen = marks.changes;
    api.get('/api/later').then((l) => home && (home.later = l.slice(0, 24))).catch(() => {});
  });
  async function unlater(x) {
    home.later = home.later.filter((y) => y.id !== x.id);
    await setLater(x.id, false).catch(() => {});
  }

  function itemHref(it) {
    return links.page(it.title.id, it.video_id);
  }
</script>

<div class="page">
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if home}
    <section class="decide">
      <div class="words">
        <p class="hello">{greeting(session.profile.keep_history ? session.profile.name : '')}</p>
        <h2>{t('home.decide')}</h2>
        <p class="muted">{t('home.decide-hint')}</p>
      </div>
      <div class="chips">
        <button class="pill" aria-pressed={kind === 'movie'} onclick={() => (kind = toggle(kind, 'movie'))}>{t('kind.movie')}</button>
        <button class="pill" aria-pressed={kind === 'series'} onclick={() => (kind = toggle(kind, 'series'))}>{t('kind.series')}</button>
        {#each topGenres as g (g.id)}
          <button class="pill" aria-pressed={genre === g.id} onclick={() => (genre = toggle(genre, g.id))}>{genreName(g.id, g.name)}</button>
        {/each}
      </div>
      <div class="go">
        <button class="btn surprise" onclick={surprise}>
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="4"></rect><circle cx="8.5" cy="8.5" r="1.3" fill="currentColor"></circle><circle cx="12" cy="12" r="1.3" fill="currentColor"></circle><circle cx="15.5" cy="15.5" r="1.3" fill="currentColor"></circle></svg>{t('row.surprise.label')}
        </button>
        <!-- Narrow phones have no room for it in the top bar. -->
        <button class="btn shuffle" onclick={() => shuffle().catch(() => {})} aria-label={t('header.shuffle')} title={t('header.shuffle')}>
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M16 3h5v5M4 20L21 3M21 16v5h-5M15 15l6 6M4 4l5 5"></path></svg>
        </button>
      </div>
      {#if surpriseNote}<p class="muted note" role="status">{surpriseNote}</p>{/if}
    </section>

    {#if home.continue.length}
      <Row label={t('home.continue')} id="row-continue">
        {#each home.continue as c (c.video_id)}
          <div class="removable">
            <TitleCard title={c.title} href={links.page(c.title.id, c.video_id)} sub={episodeName(c.episode) || left(c.progress)} progress={c.progress} bookmark={false} showProgress />
            <RemoveButton label={t('home.continue-remove', { title: c.title.title })} onclick={() => remove(c)} data-remove={c.video_id} />
          </div>
        {/each}
      </Row>
    {/if}

    {#if home.later?.length}
      <Row label={t('nav.later')} id="row-later" href={links.later()}>
        {#each home.later as x (x.id)}
          <div class="removable">
            <TitleCard title={x} sub={meta(x.year, kindName(x.kind))} bookmark={false} showProgress />
            <RemoveButton label={t('later.remove', { title: x.title })} onclick={() => unlater(x)} data-remove={x.id} />
          </div>
        {/each}
      </Row>
    {/if}

    {#each rows as row, i (row.kind + row.label)}
      <Row label={rowLabel(row)} reason={rowReason(row)} id="row-{i}">
        {#each row.items as it (it.title.id + (it.video_id || ''))}
          <TitleCard title={it.title} href={itemHref(it)} sub={meta(it.title.year, kindName(it.title.kind))}
            note={it.reason !== row.reason ? itemReason(it, row) : ''} showProgress />
        {/each}
      </Row>
    {/each}

    {#each home.genre_rows as g (g.id)}
      <Row label={genreName(g.id, g.name)} id="genre-{g.id}" href={links.browse({ genre: g.id })}
        more={g.count > g.items.length ? { href: links.browse({ genre: g.id }), label: t('home.see-all', { n: g.count }) } : null}>
        {#each g.items as tt (tt.id)}
          <TitleCard title={tt} href={links.title(tt.id)} sub={meta(tt.year, kindName(tt.kind))} showProgress />
        {/each}
      </Row>
    {/each}
  {:else if !error}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {/if}
</div>

<style>
  .decide {
    display: flex; flex-wrap: wrap; align-items: center; gap: 20px 32px;
    border-radius: 20px; padding: 28px 32px; border: 1px solid var(--border);
    background:
      radial-gradient(120% 140% at 0% 0%, var(--accent-soft), transparent 60%),
      color-mix(in srgb, var(--surface) 85%, transparent);
  }
  .words { flex: 0 1 auto; max-width: 340px; }
  .decide h2 { font-size: 22px; font-weight: 700; }
  .decide p { margin: 6px 0 0; line-height: 1.5; }
  .decide .hello { margin: 0 0 4px; font-size: 14px; font-weight: 600; color: var(--accent); }
  .chips { flex: 1 1 320px; display: flex; flex-wrap: wrap; gap: 10px; }
  .chips .pill { min-height: 44px; font-weight: 500; font-size: 14px; background: color-mix(in srgb, var(--bg) 40%, transparent); }
  .chips .pill[aria-pressed='true'] { background: var(--accent); }
  .go { display: flex; gap: 8px; }
  .surprise { border-color: var(--accent); color: var(--accent); background: transparent; min-height: 50px; padding: 0 24px; }
  .surprise:hover { background: var(--accent); color: var(--on-accent); border-color: var(--accent); }
  .surprise:hover svg { transform: rotate(-12deg); }
  .surprise svg { transition: transform var(--dur) var(--ease); }
  .shuffle { display: none; min-width: 50px; min-height: 50px; justify-content: center; padding: 0; }
  .note { flex-basis: 100%; }
  /* A card with a ✕ (Continue watching, Watch later). */
  .removable { position: relative; min-width: 0; }
  @media (max-width: 720px) {
    .words { max-width: none; }
    .decide { padding: 18px; border-radius: 16px; }
  }
  @media (max-width: 480px) {
    .shuffle { display: inline-flex; }
  }
</style>
