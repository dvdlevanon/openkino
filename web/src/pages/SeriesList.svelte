<script>
  // The Series page: the series the profile is watching, each with a play
  // button for its next episode, then every series with its progress.
  // Filter and sort live in the URL.
  import Row from '../components/Row.svelte';
  import Empty from '../components/Empty.svelte';
  import Poster from '../components/Poster.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router } from '../lib/router.svelte.js';
  import { t } from '../lib/i18n.js';

  const statuses = ['', 'not-started', 'watching', 'finished'];
  const sorts = ['added', 'name', 'year'];
  const status = $derived(statuses.includes(router.query.get('status')) ? router.query.get('status') : '');
  const sort = $derived(sorts.includes(router.query.get('sort')) ? router.query.get('sort') : 'added');

  let all = $state(null);
  let error = $state('');
  api.get('/api/series').then((x) => (all = x.series)).catch((e) => (error = e.message));

  const yours = $derived(all?.filter((s) => s.status === 'watching' && s.next) ?? []);
  const shown = $derived.by(() => {
    if (!all) return [];
    const list = all.filter((s) => !status || s.status === status);
    const by = {
      added: (a, b) => (b.title.added_at || '').localeCompare(a.title.added_at || ''),
      name: (a, b) => a.title.title.localeCompare(b.title.title),
      year: (a, b) => (b.title.year || 0) - (a.title.year || 0) || a.title.title.localeCompare(b.title.title),
    }[sort];
    return list.toSorted(by);
  });
  const share = (s) => (s.episodes ? Math.round((s.watched / s.episodes) * 100) : 0);
</script>

<div class="page">
  <h1>{t('nav.series')}</h1>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !all}
    {#if !error}<p class="muted" aria-busy="true">{t('loading')}</p>{/if}
  {:else}
    {#if yours.length && !status}
      <Row label={t('seriespage.yours')} id="series-yours">
        {#each yours as s (s.title.id)}
          <div class="go">
            <a class="card" href={links.season(s.title.id, s.next.season)} title={s.title.title}>
              <Poster title={s.title} />
              <span class="name" dir="auto">{s.title.title}</span>
            </a>
            <a class="btn primary play" href={links.watch(s.next.video_id)} data-next={s.next.video_id}
              aria-label={t('seriespage.play-label', { title: s.title.title, season: s.next.season, episode: s.next.number })}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>
              {t('seriespage.play', { season: s.next.season, episode: s.next.number })}
            </a>
          </div>
        {/each}
      </Row>
    {/if}

    <section class="all" aria-labelledby="series-all">
      <h2 id="series-all" class:visually-hidden={!yours.length || !!status}>{t('seriespage.all')}</h2>
      <div class="controls">
        <nav class="pills" aria-label={t('seriespage.filters')}>
          {#each statuses as st (st)}
            <a class="pill" href={links.series(st, sort === 'added' ? '' : sort)} aria-current={st === status ? 'page' : undefined}>{t('seriespage.filter.' + (st || 'all'))}</a>
          {/each}
        </nav>
        <nav class="pills" aria-label={t('seriespage.sorts')}>
          {#each sorts as so (so)}
            <a class="pill" href={links.series(status, so === 'added' ? '' : so)} aria-current={so === sort ? 'page' : undefined}>{t('seriespage.sort.' + so)}</a>
          {/each}
        </nav>
      </div>
      {#if !shown.length}
        <Empty title={t('seriespage.none')} />
      {:else}
        <div class="grid">
          {#each shown as s (s.title.id)}
            <a class="card" href={links.title(s.title.id)} title={s.title.title} data-series={s.title.id}>
              <Poster title={s.title} />
              {#if s.status !== 'not-started'}
                <div class="bar" aria-label={t('seriespage.watched', { n: s.watched, of: s.episodes })}><span style:width="{share(s)}%"></span></div>
              {/if}
              <span class="name" dir="auto">{s.title.title}</span>
              <span class="sub">{t('seriespage.size', { seasons: s.seasons, episodes: s.episodes })}</span>
              {#if s.status !== 'not-started'}<span class="note">{t('seriespage.watched', { n: s.watched, of: s.episodes })}</span>{/if}
            </a>
          {/each}
        </div>
      {/if}
    </section>
  {/if}
</div>

<style>
  h1 { font-size: 28px; }
  .go { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
  .card { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .card :global(.poster) { transition: transform 0.15s; }
  .card:hover :global(.poster) { transform: scale(1.03); }
  .card:hover .name { color: var(--accent); }
  .name { font-size: 14px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { font-size: 13px; color: var(--muted); }
  .note { font-size: 12px; color: var(--accent); }
  .play { min-height: 44px; padding: 0 12px; font-size: 14px; }
  .all { margin-top: 40px; }
  .all h2 { font-size: 22px; font-weight: 600; margin-bottom: 14px; }
  .controls { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 12px; margin-bottom: 20px; }
  .pills { display: flex; flex-wrap: wrap; gap: 8px; }
  .pill { display: inline-flex; align-items: center; min-height: 44px; }
  .pill[aria-current='page'] { background: var(--accent); border-color: var(--accent); color: var(--on-accent); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 24px 18px; }
  @media (max-width: 720px) {
    .grid { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px 10px; }
  }
</style>
