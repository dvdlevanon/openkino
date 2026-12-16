<script>
  import EncodeNext from '../components/EncodeNext.svelte';
  import NotForUs from '../components/NotForUs.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router, navigate } from '../lib/router.svelte.js';
  import { clock, meta, percent, runtime, src, status } from '../lib/format.js';
  import { seasonOf } from '../lib/media.js';
  import { session } from '../lib/profile.svelte.js';
  import { t } from '../lib/i18n.js';
  // A movie or a series in simple mode: play it, a few lines about it, a
  // series' episodes, and "Not for us".
  let { title, reload } = $props();

  const series = $derived(title.kind === 'series');
  const next = $derived(series ? title.up_next.find((u) => u.video_id && u.title.id === title.id) : null);
  const p = $derived(title.video?.progress);
  const resumable = $derived(!series && p && !p.watched && p.position_ms > 0);

  const season = $derived(Number(router.query.get('season')) || seasonOf(next?.video_id) || title.seasons?.[0]?.number || 1);
  let episodes = $state(null);
  let error = $state('');
  $effect(() => {
    if (!series) return;
    const n = season;
    api.get(`/api/titles/${encodeURIComponent(title.id)}/seasons/${n}`)
      .then((e) => n === season && (episodes = e)).catch((e) => (error = e.message));
  });

  // Already watched, here or elsewhere: it leaves the rows. A series is
  // marked whole.
  async function toggleWatched() {
    error = '';
    try {
      await api.put(`/api/watched/${encodeURIComponent(series ? title.id : title.video.id)}`, { watched: !title.watched });
      await reload();
      if (series) episodes = await api.get(`/api/titles/${encodeURIComponent(title.id)}/seasons/${season}`);
    } catch (e) {
      error = e.message;
    }
  }

  const names = (people, n) => people.slice(0, n).map((x) => x.name).join(', ');
</script>

<div class="page">
  <section class="top" class:plain={!title.backdrop} style:background-image={title.backdrop ? `url(${src(title.backdrop, 1280)})` : undefined}>
    <div class="words">
      <h1 dir="auto">{title.title}</h1>
      <p class="facts">{meta(title.year, series ? t('series.seasons', { n: title.seasons.length }) : runtime(title.runtime_min))}</p>
    </div>
  </section>
  <div class="do">
    {#if series && next}
      <a class="btn primary" href={links.watch(next.video_id)} data-play>
        <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>
        {t('play')}{next.args?.season ? ' · ' + t('ep.short', next.args) : ''}
      </a>
    {:else if title.video}
      <a class="btn primary" href={links.watch(title.video.id)} data-play>
        <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>
        {resumable ? t('movie.resume-from', { at: clock(p.position_ms) }) : t('play')}
      </a>
      {#if resumable}<a class="btn" href={links.watch(title.video.id, 0)}>{t('movie.from-start')}</a>{/if}
    {/if}
    {#if session.profile.keep_history && (series || title.video)}
      <button class="btn" onclick={toggleWatched} aria-pressed={title.watched} data-watched>{title.watched ? '✓ ' + t('status.watched') : t('simple.watched')}</button>
    {/if}
    <NotForUs id={title.id} value={title.not_for_us} />
  </div>
  <EncodeNext titleId={title.id} />
  {#if title.overview}<p class="about" dir="auto">{title.overview}</p>{/if}
  {#if title.directors.length && !series}<p class="who muted">{t('simple.by', { names: names(title.directors, 2) })}</p>{/if}
  {#if title.cast.length}<p class="who muted">{t('simple.with', { names: names(title.cast, 4) })}</p>{/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if series}
    {#if title.seasons.length > 1}
      <div class="tabs" role="tablist" aria-label={t('series.seasons-label')}>
        {#each title.seasons as s (s.number)}
          <button class="pill" role="tab" aria-selected={s.number === season}
            onclick={() => navigate(links.season(title.id, s.number), { replace: true })}>{t('series.season', { n: s.number })}</button>
        {/each}
      </div>
    {/if}
    {#if episodes}
      <ol class="episodes">
        {#each episodes as e (e.id)}
          <li>
            <a href={links.watch(e.video_id)} aria-label={t('series.play-episode', { n: e.number, title: e.title || '' })}>
              <span class="still" style:background-image={e.still ? `url(${src(e.still, 400)})` : undefined}>
                {#if e.progress}<span class="bar"><span style:width="{percent(e.progress)}%"></span></span>{/if}
              </span>
              <span class="text">
                <span class="t" dir="auto">{e.number}. {e.title || t('series.episode', { n: e.number })}</span>
                <span class="muted d">{meta(runtime(e.runtime_min), status(e.progress))}</span>
              </span>
            </a>
          </li>
        {/each}
      </ol>
    {:else if !error}
      <p class="muted" aria-busy="true">{t('loading')}</p>
    {/if}
  {/if}
</div>

<style>
  .top {
    display: flex; align-items: flex-end; min-height: clamp(240px, 34vh, 440px); border-radius: 20px; overflow: hidden;
    background: var(--panel) center 25% / cover no-repeat;
  }
  .words { width: 100%; padding: 120px 40px 28px; color: #fff; background: linear-gradient(to top, rgba(0, 0, 0, 0.85), rgba(0, 0, 0, 0.45) 55%, transparent); }
  .plain { min-height: 0; }
  .plain .words { padding-top: 28px; }
  h1 { font-size: clamp(32px, 4.6vw, 56px); font-weight: 800; }
  .facts { margin: 8px 0 0; font-size: 15px; opacity: 0.85; }
  .do { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin: 24px 0; }
  .do .primary { min-height: 52px; padding: 0 28px; font-size: 17px; }
  .about { margin: 0 0 16px; max-width: 72ch; font-size: 17px; line-height: 1.6; color: var(--soft); }
  .who { margin: 4px 0; font-size: 15px; }
  .tabs { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 32px; }
  .episodes { list-style: none; margin: 20px 0 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  .episodes a { display: flex; align-items: center; gap: 20px; padding: 10px; border-radius: 12px; }
  .episodes a:hover { background: var(--surface-2); }
  .still {
    flex: 0 0 180px; height: 101px; border-radius: 8px; background: var(--panel) center / cover no-repeat;
    display: flex; flex-direction: column; justify-content: flex-end; overflow: hidden;
  }
  .still .bar { display: block; border-radius: 0; }
  .still .bar span { display: block; }
  .text { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .t { font-weight: 600; font-size: 16px; }
  .d { font-size: 13px; }
  @media (max-width: 720px) {
    .words { padding: 90px 18px 18px; }
    .top { border-radius: 14px; }
    .still { flex-basis: 120px; height: 68px; }
    .episodes a { gap: 12px; padding: 8px 0; }
  }
</style>
