<script>
  import TitleCard from '../components/TitleCard.svelte';
  import Row from '../components/Row.svelte';
  import { api } from '../lib/api.js';
  import { links, query } from '../lib/paths.js';
  import { navigate } from '../lib/router.svelte.js';
  import { session, shuffle } from '../lib/profile.svelte.js';
  import { meta, left } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import { rowLabel, rowReason, itemReason, genreName, kindName } from '../lib/words.js';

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

  function itemHref(it) {
    return links.page(it.title.id, it.video_id);
  }
</script>

<div class="page">
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if home}
    <section class="decide">
      <div class="words">
        <h2>{t('home.decide')}</h2>
        <p class="muted">{t('home.decide-hint')}</p>
      </div>
      <div class="chips">
        <button class="pill" aria-pressed={kind === 'movie'} onclick={() => (kind = toggle(kind, 'movie'))}>{t('kind.movie')}</button>
        <button class="pill" aria-pressed={kind === 'series'} onclick={() => (kind = toggle(kind, 'series'))}>{t('kind.series')}</button>
        {#each home.genres.slice(0, 6) as g (g.id)}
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
          <div class="resume">
            <TitleCard title={c.title} href={links.page(c.title.id, c.video_id)} sub={c.episode || left(c.progress)} progress={c.progress} showProgress />
            <button class="remove" onclick={() => remove(c)} aria-label={t('home.continue-remove', { title: c.title.title })}
              title={t('home.continue-remove', { title: c.title.title })} data-remove={c.video_id}>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"></path></svg>
            </button>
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
  .words { flex: 0 1 auto; }
  .decide h2 { font-size: 22px; font-weight: 700; }
  .decide p { margin: 6px 0 0; line-height: 1.5; }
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
  /* A continue card's ✕: on hover (always on touch screens). */
  .resume { position: relative; min-width: 0; }
  .remove {
    position: absolute; top: 8px; inset-inline-end: 8px; z-index: 1; width: 44px; height: 44px; padding: 0;
    display: inline-flex; align-items: center; justify-content: center; border-radius: 50%;
    border: 1px solid rgba(255, 255, 255, 0.18); background: rgba(10, 10, 14, 0.72); color: #fff;
    backdrop-filter: blur(6px); opacity: 0; transform: scale(0.85);
    transition: opacity var(--dur) var(--ease), transform var(--dur) var(--ease), background var(--dur-fast);
  }
  .resume:hover .remove, .remove:focus-visible { opacity: 1; transform: scale(1); }
  .remove:hover { background: var(--bad); border-color: var(--bad); color: #111; }
  .remove:active { transform: scale(0.9); }
  @media (hover: none) and (pointer: coarse) {
    .remove { opacity: 1; transform: none; width: 44px; height: 44px; }
  }
  @media (max-width: 720px) {
    .decide { padding: 18px; border-radius: 16px; }
  }
  @media (max-width: 480px) {
    .shuffle { display: inline-flex; }
  }
</style>
