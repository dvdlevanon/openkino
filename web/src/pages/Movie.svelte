<script>
  import Choices from '../components/Choices.svelte';
  import Credits from '../components/Credits.svelte';
  import GenreLinks from '../components/GenreLinks.svelte';
  import UpNext from '../components/UpNext.svelte';
  import EncodeNext from '../components/EncodeNext.svelte';
  import TechDetails from '../components/TechDetails.svelte';
  import Links from '../components/Links.svelte';
  import JourneyPanel from '../components/JourneyPanel.svelte';
  import Rate from '../components/Rate.svelte';
  import LaterButton from '../components/LaterButton.svelte';
  import Trivia from '../components/Trivia.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { runtime, clock, src } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import NotForUs from '../components/NotForUs.svelte';
  import CopyButton from '../components/CopyButton.svelte';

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
  const video = $derived(title.video);
  const p = $derived(video?.progress);
  const resumable = $derived(p && !p.watched && p.position_ms > 0);
  let error = $state('');

  async function toggleWatched() {
    error = '';
    try {
      await api.put(`/api/watched/${encodeURIComponent(video.id)}`, { watched: !title.watched });
      await reload();
    } catch (e) {
      error = e.message;
    }
  }
</script>

<div class="page">
  <div class="layout">
    <div class="main">
      {#if video}
        <a class="play" href={links.watch(video.id)} aria-label={resumable ? t('movie.resume-label', { title: title.title, at: clock(p.position_ms) }) : t('movie.play-label', { title: title.title })}
          style:background-image={title.backdrop ? `url(${src(title.backdrop, 1280)})` : undefined}>
          <span class="disc"><svg width="34" height="34" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg></span>
          {#if resumable}<span class="from">{t('movie.resume-from', { at: clock(p.position_ms) })}</span>{/if}
        </a>
      {:else}
        <div class="play"><span class="from">{t('movie.no-video')}</span></div>
      {/if}
      <div class="head">
        <div class="names">
          <h1 dir="auto">{title.title}</h1>
          {#if title.original_title}<p class="orig muted">{title.original_title}</p>{/if}
          <div class="facts muted">
            {#if title.year}<span>{title.year}</span>{/if}
            {#if title.runtime_min}<span>{runtime(title.runtime_min)}</span>{/if}
            <GenreLinks genres={title.genres} />
          </div>
        </div>
        <div class="buttons">
          <LaterButton id={title.id} title={title.title} value={title.later} />
          <NotForUs id={title.id} value={title.not_for_us} undo />
          {#if resumable}<a class="btn" href={links.watch(video.id, 0)}>{t('movie.from-start')}</a>{/if}
          {#if video}
            <button class="btn" onclick={toggleWatched} aria-pressed={title.watched}>{title.watched ? '✓ ' + t('status.watched') : t('movie.mark-as-watched')}</button>
            <CopyButton id={title.id} what={title.year ? `${title.title} (${title.year})` : title.title} />
          {/if}
        </div>
      </div>
      <div class="mine"><Rate id={title.id} value={title.my_rating} /></div>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <EncodeNext titleId={title.id} />
      {#if title.overview}<p class="overview" dir="auto">{title.overview}</p>{/if}
      {#if video}<Choices {video} titleId={title.id} onchange={reload} />{/if}
    </div>
    <div class="side">
      <JourneyPanel journeys={linked?.journeys} />
      <UpNext items={title.up_next} />
    </div>
  </div>
  <Links data={linked} only="shelves" />
  <Trivia id={title.id} />
  <Credits {title} />
  {#if video}
    <details class="geek">
      <summary>{t('tech.title')}</summary>
      <TechDetails {video} />
    </details>
  {/if}
</div>

<style>
  .layout { display: flex; flex-wrap: wrap; gap: 40px; }
  .main { flex: 999 1 640px; min-width: 0; display: flex; flex-direction: column; gap: 20px; }
  .side { flex: 1 1 300px; display: flex; flex-direction: column; gap: 28px; }
  .play {
    position: relative; display: flex; align-items: center; justify-content: center; aspect-ratio: 16 / 9;
    border-radius: 14px; background: var(--panel) center / cover no-repeat; overflow: hidden;
  }
  .disc {
    width: 88px; height: 88px; border-radius: 50%; background: var(--accent); color: var(--on-accent);
    display: flex; align-items: center; justify-content: center; box-shadow: 0 4px 24px rgba(0, 0, 0, 0.5);
    transition: transform 0.15s;
  }
  .play:hover .disc { transform: scale(1.08); }
  .from {
    position: absolute; inset-inline-start: 16px; bottom: 14px; font-size: 14px; color: var(--text);
    background: rgba(0, 0, 0, 0.6); padding: 6px 10px; border-radius: 6px;
  }
  .head { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 16px; }
  .names { flex: 1 1 360px; }
  h1 { font-size: clamp(32px, 4vw, 44px); font-weight: 700; margin-bottom: 8px; }
  .orig { margin: -4px 0 8px; }
  .facts { display: flex; flex-wrap: wrap; gap: 6px 14px; font-size: 14px; }
  .buttons { display: flex; flex-wrap: wrap; gap: 10px; }
  .mine { margin-top: -6px; }
  .geek { margin-top: 32px; border-top: 1px solid var(--border); padding-top: 16px; }
  .geek summary { cursor: pointer; font-weight: 600; font-size: 16px; color: var(--soft); padding: 10px 0; }
  .geek summary:hover { color: var(--text); }
  .geek[open] summary { margin-bottom: 12px; }
  .overview { margin: 0; font-size: 16px; line-height: 1.6; color: var(--soft); max-width: 760px; }
</style>
