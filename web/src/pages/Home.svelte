<script>
  import TitleCard from '../components/TitleCard.svelte';
  import Row from '../components/Row.svelte';
  import { api } from '../lib/api.js';
  import { links, query } from '../lib/paths.js';
  import { navigate } from '../lib/router.svelte.js';
  import { runtime, meta, left, percent, src } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import { rowLabel, rowReason, itemReason, genreName, genreNames, kindName } from '../lib/words.js';

  let home = $state(null);
  let error = $state('');
  api.get('/api/home').then((h) => (home = h)).catch((e) => (error = e.message));

  const hero = $derived(home?.continue[0]);
  const rows = $derived(home?.rows.filter((r) => r.kind !== 'surprise') ?? []);

  // "Surprise me": a random unwatched title, optionally narrowed first.
  let kind = $state('');
  let genre = $state('');
  let surpriseNote = $state('');
  async function surprise() {
    surpriseNote = '';
    try {
      const h = await api.get('/api/home' + query({ surprise_kind: kind, surprise_genre: genre }));
      const pick = h.rows.find((r) => r.kind === 'surprise')?.items[0];
      if (pick) navigate(links.title(pick.title.id));
      else surpriseNote = t('home.surprise-none');
    } catch (e) {
      surpriseNote = e.message;
    }
  }
  const toggle = (cur, v) => (cur === v ? '' : v);

  function itemHref(it) {
    return it.video_id ? links.watch(it.video_id) : links.title(it.title.id);
  }
</script>

<div class="page">
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if home}
    <section class="top">
      {#if hero}
        <div class="hero" style:background-image={hero.title.backdrop ? `url(${src(hero.title.backdrop, 1280)})` : undefined}>
          <div class="shade">
            <span class="kicker">{t('home.continue-kicker')}</span>
            <h1 dir="auto">{hero.title.title}</h1>
            <span class="muted">{meta(hero.episode, hero.title.year, genreNames(hero.title.genres?.slice(0, 2)).join(', '), runtime(hero.title.runtime_min))}</span>
            <div class="prog">
              <div class="bar"><span style:width="{percent(hero.progress)}%"></span></div>
              <span class="muted">{left(hero.progress)}</span>
            </div>
            <div class="actions">
              <a class="btn primary" href={links.watch(hero.video_id)}>
                <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>{t('home.resume')}
              </a>
              <a class="btn" href={links.title(hero.title.id)}>{t('home.details')}</a>
            </div>
          </div>
        </div>
      {:else}
        <div class="hero welcome">
          <div class="shade">
            <span class="kicker">{t('home.welcome-kicker')}</span>
            <h1>{t('home.welcome')}</h1>
            <span class="muted">{t('home.welcome-hint')}</span>
          </div>
        </div>
      {/if}
      <div class="decide">
        <h2>{t('home.decide')}</h2>
        <p class="muted">{t('home.decide-hint')}</p>
        <div class="chips">
          <button class="pill" aria-pressed={kind === 'movie'} onclick={() => (kind = toggle(kind, 'movie'))}>{t('kind.movie')}</button>
          <button class="pill" aria-pressed={kind === 'series'} onclick={() => (kind = toggle(kind, 'series'))}>{t('kind.series')}</button>
          {#each home.genres.slice(0, 6) as g (g.id)}
            <button class="pill" aria-pressed={genre === g.id} onclick={() => (genre = toggle(genre, g.id))}>{genreName(g.id, g.name)}</button>
          {/each}
        </div>
        <div class="grow"></div>
        <button class="btn surprise" onclick={surprise}>
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M16 3h5v5M4 20L21 3M21 16v5h-5M15 15l6 6M4 4l5 5"></path></svg>{t('row.surprise.label')}
        </button>
        {#if surpriseNote}<p class="muted" role="status">{surpriseNote}</p>{/if}
      </div>
    </section>

    {#if home.continue.length > 1}
      <Row label={t('home.continue')} id="row-continue">
        {#each home.continue as c (c.video_id)}
          <TitleCard title={c.title} href={links.watch(c.video_id)} sub={c.episode || left(c.progress)} progress={c.progress} showProgress />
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

    {#if home.genres.length}
      <section class="genres">
        <h2 class="section-title">{t('home.genres')}</h2>
        <div class="grid">
          {#each home.genres as g (g.id)}
            <a class="genre" href={links.browse({ genre: g.id })}>{genreName(g.id, g.name)}<span class="muted">{g.count}</span></a>
          {/each}
        </div>
      </section>
    {/if}
  {:else if !error}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {/if}
</div>

<style>
  .top { display: flex; flex-wrap: wrap; gap: 32px; align-items: stretch; }
  .hero {
    flex: 2 1 560px; min-height: 380px; border-radius: 16px; background: var(--panel) center / cover no-repeat;
    overflow: hidden; display: flex;
  }
  .shade {
    flex: 1; display: flex; flex-direction: column; justify-content: flex-end; gap: 14px; padding: 48px;
    background: linear-gradient(to top, rgba(14, 15, 18, 0.92), rgba(14, 15, 18, 0.35) 60%, rgba(14, 15, 18, 0.1));
  }
  .kicker { font-size: 13px; font-weight: 600; letter-spacing: 0.08em; color: var(--accent); }
  h1 { font-size: clamp(36px, 5vw, 56px); font-weight: 700; line-height: 1; }
  .prog { display: flex; align-items: center; gap: 12px; max-width: 420px; }
  .prog .bar { flex: 1; }
  .prog span { font-size: 13px; }
  .actions { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 6px; }
  .decide {
    flex: 1 1 300px; border-radius: 16px; background: var(--surface); padding: 32px;
    display: flex; flex-direction: column; gap: 14px;
  }
  .decide h2 { font-size: 22px; }
  .decide p { margin: 0; line-height: 1.5; }
  .chips { display: flex; flex-wrap: wrap; gap: 8px; }
  .chips .pill { min-height: 40px; font-weight: 500; font-size: 14px; }
  .grow { flex: 1; }
  .surprise { border-color: var(--accent); color: var(--accent); background: transparent; min-height: 48px; }
  .genres { margin-top: 40px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 12px; }
  .genre {
    display: flex; justify-content: space-between; align-items: center; min-height: 64px; padding: 0 18px;
    border-radius: var(--radius); background: var(--surface); border: 1px solid var(--line); font-weight: 500;
  }
  .genre:hover { background: var(--surface-2); }
  .genre span { font-size: 13px; }
  @media (max-width: 720px) {
    .top { gap: 16px; }
    .hero { min-height: 240px; flex-basis: 100%; }
    .shade { padding: 20px; gap: 10px; }
    .decide { padding: 20px; }
    .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  }
</style>
