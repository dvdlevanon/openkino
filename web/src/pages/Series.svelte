<script>
  import Rate from '../components/Rate.svelte';
  import LaterButton from '../components/LaterButton.svelte';
  import Trivia from '../components/Trivia.svelte';
  import Credits from '../components/Credits.svelte';
  import EncodeNext from '../components/EncodeNext.svelte';
  import GenreLinks from '../components/GenreLinks.svelte';
  import Poster from '../components/Poster.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import Row from '../components/Row.svelte';
  import Links from '../components/Links.svelte';
  import JourneyPanel from '../components/JourneyPanel.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router, navigate } from '../lib/router.svelte.js';
  import { runtime, percent, status, src, meta } from '../lib/format.js';
  import { languageName } from '../lib/catalog.js';
  import { candidates } from '../lib/subs.js';
  import { seasonOf } from '../lib/media.js';
  import { getPref, setPref } from '../lib/prefs.js';
  import { session } from '../lib/profile.svelte.js';
  import { t } from '../lib/i18n.js';
  import NotForUs from '../components/NotForUs.svelte';
  import CopyButton from '../components/CopyButton.svelte';
  import { upNextReason } from '../lib/words.js';

  let { title, reload } = $props();
  // The journeys and shelves the title is on: journeys beside it, shelves
  // above the cast.
  const titleId = $derived(title.id);
  let linked = $state(null);
  $effect(() => {
    const id = titleId;
    linked = null;
    api.get('/api/titles/' + encodeURIComponent(id) + '/links').then((d) => { if (id === titleId) linked = d; }).catch(() => {}); // extra: none on an error
  });

  // The next episode to play, from the server's up next.
  const next = $derived(title.up_next.find((u) => u.video_id && u.title.id === title.id));
  const others = $derived(title.up_next.filter((u) => u !== next));
  const season = $derived(
    Number(router.query.get('season')) || seasonOf(next?.video_id) || title.seasons[0]?.number || 1,
  );

  let episodes = $state(null);
  let error = $state('');
  async function loadSeason(n) {
    try {
      episodes = await api.get(`/api/titles/${encodeURIComponent(title.id)}/seasons/${n}`);
    } catch (e) {
      error = e.message;
    }
  }
  $effect(() => {
    loadSeason(season);
  });

  const nextEp = $derived(episodes?.find((e) => e.video_id === next?.video_id));
  const resuming = $derived(nextEp?.progress && nextEp.progress.position_ms > 0 && !nextEp.progress.watched);
  const nextLabel = $derived(
    !next ? '' : next.args?.season ? t('ep.short', next.args) : next.reason.replace(/^Next: /, '').replace(/:.*$/, ''),
  );

  // Series-wide subtitles: a language for every episode. It is this
  // profile's language for the series, and the shared default version.
  const pid = session.profile.id;
  const langs = $derived([...new Set((episodes || []).flatMap((e) => e.subtitle_languages))]);
  const startLang = () => getPref(pid, 'subs.' + title.id, '');
  let seriesLang = $state(startLang());
  async function setSeriesLanguage(e) {
    const lang = e.currentTarget.value;
    seriesLang = lang;
    setPref(pid, 'subs.' + title.id, lang);
    if (lang === 'off' || lang === '') return;
    const ep = nextEp || episodes?.find((x) => x.subtitle_languages.includes(lang));
    if (!ep) return;
    try {
      const v = await api.get('/api/videos/' + encodeURIComponent(ep.video_id));
      const best = candidates(v, lang)[0];
      if (best) await api.put(`/api/subtitles/${encodeURIComponent(v.id)}/choice`, { language: lang, file: best.file, scope: 'series' });
    } catch (err) {
      error = err.message;
    }
  }

  async function toggleWatched(ep) {
    error = '';
    try {
      await api.put(`/api/watched/${encodeURIComponent(ep.video_id)}`, { watched: !ep.progress?.watched });
      await Promise.all([loadSeason(season), reload()]);
    } catch (e) {
      error = e.message;
    }
  }

  const creators = $derived((title.directors.length ? title.directors : title.writers).slice(0, 2).map((p) => p.name).join(', '));
</script>

<div class="page">
  <section class="top">
    <div class="poster"><Poster {title} sizes="240px" eager /></div>
    <div class="info">
      <span class="kicker">{t('series.kicker')}</span>
      <h1 dir="auto">{title.title}</h1>
      <div class="facts muted">
        {#if title.year}<span>{title.year}</span>{/if}
        <span>{t('series.seasons', { n: title.seasons.length })}</span>
        {#if title.runtime_min}<span>{t('series.episode-length', { time: runtime(title.runtime_min) })}</span>{/if}
        <GenreLinks genres={title.genres} />
        {#if creators}<span>{t('series.created-by', { names: creators })}</span>{/if}
      </div>
      <Rate id={title.id} value={title.my_rating} />
      {#if title.overview}<p class="overview" dir="auto">{title.overview}</p>{/if}
      <EncodeNext titleId={title.id} />
      <div class="actions">
        {#if next}
          <a class="btn primary" href={links.watch(next.video_id)}>
            <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>
            {resuming ? t('home.resume') : t('play')} {nextLabel}
          </a>
        {:else if title.watched}
          <span class="muted done">{t('series.all-watched')}</span>
        {/if}
        <LaterButton id={title.id} title={title.title} value={title.later} />
        <NotForUs id={title.id} value={title.not_for_us} undo />
        <CopyButton id={title.id} what={title.title} />
        {#if langs.length}
          <label class="seriesubs">
            <span>{t('series.subtitles')}</span>
            <select class="select" value={seriesLang} onchange={setSeriesLanguage} name="series-subtitles">
              <option value="">{t('series.usual-language')}</option>
              {#each langs as l}<option value={l}>{languageName(l)}</option>{/each}
              <option value="off">{t('subs.off')}</option>
            </select>
          </label>
        {/if}
      </div>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
    </div>
    {#if linked?.journeys.length}<div class="side"><JourneyPanel journeys={linked.journeys} /></div>{/if}
  </section>

  <section class="seasons">
    <div class="tabs" role="tablist" aria-label={t('series.seasons-label')}>
      {#each title.seasons as s (s.number)}
        <button class="pill" role="tab" aria-selected={s.number === season}
          onclick={() => navigate(links.season(title.id, s.number), { replace: true })}>
          {t('series.season', { n: s.number })}{#if s.watched}<bdi class="count">{s.watched >= s.episodes ? '✓' : `${s.watched}/${s.episodes}`}</bdi>{/if}
        </button>
      {/each}
      <span class="copyseason">
        <CopyButton id={title.id} {season} what={t('copy.what-season', { title: title.title, n: season })} label={t('copy.season', { n: season })} />
      </span>
    </div>
    {#if episodes}
      <div role="tabpanel" aria-label={t('series.season', { n: season })}><ol class="episodes">
        {#each episodes as e (e.id)}
          <li class="ep">
            <a class="open" href={links.watch(e.video_id)} aria-label={t('series.play-episode', { n: e.number, title: e.title || '' })}>
              <span class="num">{e.number}</span>
              <div class="still" style:background-image={e.still ? `url(${src(e.still, 400)})` : undefined}>
                {#if e.progress}<div class="bar"><span style:width="{percent(e.progress)}%"></span></div>{/if}
              </div>
              <div class="text">
                <span class="t" dir="auto">{e.title || t('series.episode', { n: e.number })}</span>
                <span class="muted d">{runtime(e.runtime_min)}</span>
                {#if e.overview}<span class="o" dir="auto">{e.overview}</span>{/if}
              </div>
              <span class="st" class:watched={e.progress?.watched}>{status(e.progress)}</span>
            </a>
            <Rate id={e.id} value={e.my_rating} compact />
            <CopyButton id={e.id} variant="icon" what={`${title.title} ${t('ep.short', { season: e.season, episode: e.number })}`} />
            <button class="btn ghost mark" onclick={() => toggleWatched(e)} aria-pressed={!!e.progress?.watched}
              aria-label={t(e.progress?.watched ? 'series.mark-unwatched-label' : 'series.mark-watched-label', { n: e.number })}>
              {e.progress?.watched ? '✓' : t('movie.mark-watched')}
            </button>
          </li>
        {/each}
      </ol></div>
    {:else if !error}
      <p class="muted" aria-busy="true">{t('loading')}</p>
    {/if}
  </section>

  {#if others.length}
    <Row label={t('series.more-like-this')} id="row-more">
      {#each others as it (it.title.id)}
        <TitleCard title={it.title} href={links.title(it.title.id)} sub={meta(it.title.year)} note={upNextReason(it)} />
      {/each}
    </Row>
  {/if}
  <Links data={linked} only="shelves" />
  <Trivia id={title.id} />
  <Credits {title} />
</div>

<style>
  .top { display: flex; flex-wrap: wrap; gap: 40px; }
  .poster { flex: 0 0 240px; }
  .side { flex: 1 1 280px; max-width: 360px; }
  .info { flex: 999 1 480px; min-width: 0; display: flex; flex-direction: column; gap: 14px; justify-content: flex-end; }
  .kicker { font-size: 13px; font-weight: 600; letter-spacing: 0.08em; color: var(--muted); }
  h1 { font-size: clamp(32px, 4vw, 48px); font-weight: 700; }
  .facts { display: flex; flex-wrap: wrap; gap: 6px 14px; font-size: 14px; }
  .overview { margin: 0; max-width: 720px; font-size: 16px; line-height: 1.6; color: var(--soft); }
  .actions { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 12px; margin-top: 6px; }
  .actions .btn.primary { min-height: 48px; }
  .done { align-self: center; }
  .seriesubs { display: flex; flex-direction: column; gap: 6px; font-size: 13px; color: var(--muted); }
  .seriesubs select { color: var(--text); min-width: 220px; }
  .seasons { margin-top: 40px; }
  .tabs { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 20px; }
  .count { margin-inline-start: 8px; font-weight: 400; font-size: 13px; opacity: 0.75; }
  .episodes { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  .ep { display: flex; align-items: center; gap: 8px; border-radius: 12px; }
  .ep:hover { background: var(--surface-2); }
  .open { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: 12px 20px; padding: 12px; }
  .num { width: 32px; font-family: var(--display); font-size: 22px; color: var(--muted); text-align: center; }
  .still {
    flex: 0 0 200px; height: 112px; border-radius: 8px; background: var(--panel) center / cover no-repeat;
    display: flex; flex-direction: column; justify-content: flex-end; overflow: hidden;
  }
  .still .bar { border-radius: 0; }
  .text { flex: 1 1 280px; display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .t { font-weight: 600; font-size: 16px; }
  .d { font-size: 13px; }
  .o { font-size: 14px; color: var(--soft); line-height: 1.45; }
  .st { font-size: 13px; color: var(--muted); min-width: 90px; text-align: end; }
  .st.watched { color: var(--good); }
  .mark { flex: 0 0 auto; margin-inline-end: 8px; font-weight: 500; font-size: 14px; opacity: 0; }
  .ep:hover .mark, .mark:focus-visible, .mark[aria-pressed='true'] { opacity: 1; }
  @media (hover: none) { .mark { opacity: 1; } }
  @media (max-width: 720px) {
    .top { gap: 20px; }
    .poster { flex-basis: 140px; }
    .still { flex-basis: 132px; height: 74px; }
    .num { display: none; }
    .st { min-width: 0; text-align: start; }
  }
  .copyseason { margin-inline-start: auto; }
</style>
