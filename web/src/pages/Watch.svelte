<script>
  import { episodeName } from '../lib/words.js';
  import { nameThisPage } from '../lib/pagetitle.svelte.js';
  import { onDestroy } from 'svelte';
  import SubtitleOverlay from '../components/SubtitleOverlay.svelte';
  import PlayerPanel from '../components/PlayerPanel.svelte';
  import InfoDrawer from '../components/InfoDrawer.svelte';
  import Rate from '../components/Rate.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router, navigate, backLink } from '../lib/router.svelte.js';
  import { clock } from '../lib/format.js';
  import { seasonOf } from '../lib/media.js';
  import { t, locale } from '../lib/i18n.js';
  import { upNextReason } from '../lib/words.js';
  import { chosen, pickLanguage } from '../lib/subs.js';
  import { parse, active } from '../lib/vtt.js';
  import { apply, nudge } from '../lib/syncmap.js';
  import { getPref, setPref } from '../lib/prefs.js';
  import CopyDialog from '../components/CopyDialog.svelte';
  import { session, choose } from '../lib/profile.svelte.js';

  let { videoId } = $props();
  const pid = session.profile.id;
  const enc = encodeURIComponent;

  let video = $state(null);
  let title = $state(null);
  let error = $state('');
  let el = $state(); // the <video>
  let copying = $state(false); // the copy-to-USB dialog is open
  let stage = $state(); // what goes full screen

  let playing = $state(false);
  let nowMs = $state(0); // video time, updated a few times a second
  let durMs = $state(0);
  let ended = $state(false);
  let blocked = $state(false); // autoplay refused: a click must start it
  let panel = $state(false); // audio & subtitles
  let info = $state(false); // the info drawer
  let episode = $state(null); // the episode playing, for its title and overview
  let idle = $state(false);
  // Volume, remembered per profile in this browser.
  const startVolume = () => Math.min(1, Math.max(0, Number(getPref(pid, 'volume', '1')) || 0));
  let volume = $state(startVolume());
  let muted = $state(getPref(pid, 'muted', '') === '1');

  // Subtitles: the language (this profile's), the file (shared choice),
  // its cues and sync map.
  let language = $state('off');
  let sub = $state(null);
  let cues = $state.raw([]);
  let anchors = $state.raw([]);
  let showing = $state.raw([]);
  const shifted = $derived(apply(anchors, cues));
  let audio = $state(0);
  let style = $state({ ...session.profile.subtitle_style });

  let syncState = $state('saved');
  let findState = $state({ busy: false, message: '' });
  let exportState = $state({ busy: false, message: '' });

  async function load() {
    try {
      video = await api.get('/api/videos/' + enc(videoId));
      style = { ...video.subtitle_style };
      audio = video.audio_choice ?? video.audio[0]?.index ?? 0;
      language = pickLanguage(video, getPref(pid, 'subs.' + video.title_id, getPref(pid, 'subs', video.default_subtitle_language)));
      await showSubtitle(language === 'off' ? null : chosen(video, language));
      api.get('/api/titles/' + enc(video.title_id)).then((t) => {
        title = t;
        nameThisPage(t.title + (video.episode ? ' · ' + episodeName(video.episode) : ''));
      }).catch(() => {});
      if (seasonOf(video.id)) {
        api.get(`/api/titles/${enc(video.title_id)}/seasons/${seasonOf(video.id)}`)
          .then((eps) => (episode = eps.find((x) => x.video_id === video.id) ?? null))
          .catch(() => {});
      }
    } catch (e) {
      error = e.status === 404 ? t('watch.not-found') : e.message;
    }
  }
  load();

  async function showSubtitle(s) {
    sub = s;
    anchors = s?.sync ?? [];
    cues = [];
    if (!s) return;
    try {
      const r = await fetch(s.url, { cache: 'no-cache' });
      if (!r.ok) throw new Error(`${r.status} ${r.statusText}`);
      if (sub === s) cues = parse(await r.text());
    } catch (e) {
      error = t('watch.subtitle-failed', { why: e.message });
    }
  }

  // Where to start: ?t= (seconds), else where this profile left off.
  function startAt() {
    const t = router.query.get('t');
    if (t !== null) return Number(t) * 1000 || 0;
    const p = video.progress;
    if (p && !p.watched && p.position_ms > 0 && p.position_ms < (p.duration_ms || Infinity) - 10000) return p.position_ms;
    return 0;
  }

  function setVolume(v) {
    volume = Math.min(1, Math.max(0, Math.round(v * 100) / 100));
    muted = volume === 0;
    if (el) {
      el.volume = volume;
      el.muted = muted;
    }
    setPref(pid, 'volume', String(volume));
    setPref(pid, 'muted', muted ? '1' : '');
  }
  function toggleMute() {
    if (muted && volume === 0) return setVolume(0.5);
    muted = !muted;
    if (el) el.muted = muted;
    setPref(pid, 'muted', muted ? '1' : '');
  }

  function onMeta() {
    el.volume = volume;
    el.muted = muted;
    durMs = isFinite(el.duration) ? el.duration * 1000 : video.duration_ms;
    const at = startAt();
    if (at > 0) el.currentTime = at / 1000;
    applyAudio();
    el.play().catch(() => (blocked = true));
  }

  // The frame loop moves the subtitles; the state the controls show is
  // updated only when it changes enough to matter.
  let frame;
  function tick() {
    if (el) {
      const t = el.currentTime * 1000;
      const now = active(shifted, t);
      if (now.length !== showing.length || now.some((c, i) => c !== showing[i])) showing = now;
      if (Math.abs(t - nowMs) >= 200) nowMs = t;
    }
    frame = requestAnimationFrame(tick);
  }
  frame = requestAnimationFrame(tick);

  // Progress: every few seconds while playing, on pause, at the end, and
  // when leaving. Each save says how long the video really played since
  // the last one, seeks left out: the server tells a start from a peek.
  let lastSave = 0;
  let played = 0; // ms played since the last save
  let lastAt = null; // the position at the last timeupdate, while playing
  function save(keepalive = false) {
    if (!el || !video || !isFinite(el.duration) || el.duration <= 0) return;
    lastSave = Date.now();
    const body = { position_ms: Math.round(el.currentTime * 1000), duration_ms: Math.round(el.duration * 1000), played_ms: Math.round(played) };
    played = 0;
    api.put('/api/progress/' + enc(videoId), body, { keepalive }).catch(() => {});
  }
  function onTime() {
    nowMs = el.currentTime * 1000;
    // Time updates come four times a second or so: a bigger step is a seek.
    const step = nowMs - (lastAt ?? nowMs);
    if (playing && step > 0 && step < 2000 * (el.playbackRate || 1)) played += step;
    lastAt = playing ? nowMs : null;
    if (playing && Date.now() - lastSave > 5000) save();
  }
  function onEnded() {
    playing = false;
    ended = true;
    save();
    if (video) api.get('/api/titles/' + enc(video.title_id)).then((t) => (title = t)).catch(() => {});
  }
  const leave = () => save(true);
  window.addEventListener('pagehide', leave);
  onDestroy(() => {
    cancelAnimationFrame(frame);
    window.removeEventListener('pagehide', leave);
    clearTimeout(idleTimer);
    clearTimeout(syncTimer);
    clearTimeout(styleTimer);
    if (syncState === 'unsaved') saveSync(true);
    save(true);
  });

  // The next episode, once this one is over.
  const next = $derived(title?.up_next.find((u) => u.video_id && u.video_id !== videoId && u.title.id === title.id));

  // Controls.
  // Copy what is playing to a USB drive: paused while the dialog is open.
  function openCopy() {
    el?.pause();
    copying = true;
  }
  const copyName = $derived(!video ? '' : video.episode ? `${title?.title || ''} ${episodeName(video.episode)}`.trim() : title?.title || '');

  function toggle() {
    if (!el) return;
    if (el.paused) {
      ended = false;
      blocked = false;
      el.play().catch(() => (blocked = true));
    } else el.pause();
  }
  function skip(s) {
    if (el) el.currentTime = Math.max(0, Math.min(el.duration || 0, el.currentTime + s));
  }
  function seek(e) {
    if (el) el.currentTime = Number(e.currentTarget.value) / 1000;
  }
  function fullscreen() {
    if (document.fullscreenElement) document.exitFullscreen();
    else stage?.requestFullscreen?.().catch(() => {});
  }
  // A click on the picture plays or pauses; a double click goes full
  // screen and back instead, so the click waits a moment for a second one.
  let clickTimer;
  function clickPicture() {
    clearTimeout(clickTimer);
    clickTimer = setTimeout(toggle, 250);
  }
  function doubleClickPicture() {
    clearTimeout(clickTimer);
    fullscreen();
  }
  // The mouse wheel over the picture turns the volume: up for louder, 5% a
  // notch. A touchpad's small steps add up to notches.
  let wheelSum = 0;
  let volumeNote = $state('');
  let noteTimer;
  function wheel(e) {
    if (e.ctrlKey || !e.deltaY) return; // ctrl + wheel is the browser's zoom
    e.preventDefault();
    wheelSum += e.deltaMode === 1 ? e.deltaY * 33 : e.deltaMode === 2 ? e.deltaY * 100 : e.deltaY;
    const notches = Math.trunc(wheelSum / 100);
    if (!notches) return;
    wheelSum -= notches * 100;
    setVolume((muted ? 0 : volume) - notches * 0.05);
    volumeNote = t('watch.volume-at', { n: Math.round(volume * 100) });
    clearTimeout(noteTimer);
    noteTimer = setTimeout(() => (volumeNote = ''), 1200);
    wake();
  }
  let idleTimer;
  function wake() {
    idle = false;
    clearTimeout(idleTimer);
    idleTimer = setTimeout(() => (idle = playing && !panel && !info), 3000);
  }
  function key(e) {
    if (copying || e.target.closest?.('input, select, textarea, [data-rate]')) return;
    const k = e.key;
    if (k === ' ' || k === 'k') toggle();
    else if (k === 'ArrowLeft') skip(-10);
    else if (k === 'ArrowRight') skip(10);
    else if (k === 'f') fullscreen();
    else if (k === 'ArrowUp') setVolume((muted ? 0 : volume) + 0.1);
    else if (k === 'ArrowDown') setVolume(volume - 0.1);
    else if (k === 'm') toggleMute();
    else if (k === 'Escape' && (panel || info)) panel = info = false;
    else if (k === 'i') openInfo(!info);
    else return;
    e.preventDefault();
    wake();
  }

  // One side panel at a time: audio & subtitles, or info.
  function openPanel(on) {
    panel = on;
    if (on) info = false;
  }
  function openInfo(on) {
    info = on;
    if (on) panel = false;
  }

  // Subtitle choices.
  async function setLanguage(l, s) {
    language = l;
    setPref(pid, 'subs.' + video.title_id, l);
    setPref(pid, 'subs', l);
    await showSubtitle(l === 'off' ? null : s || chosen(video, l));
  }
  async function setVersion(s) {
    await showSubtitle(s);
    try {
      await api.put(`/api/subtitles/${enc(videoId)}/choice`, { language: s.language, file: s.file });
      video.subtitle_choice = [...video.subtitle_choice.filter((c) => c.language !== s.language), { language: s.language, file: s.file, scope: 'video', confirmed: true }];
    } catch (e) {
      error = e.message;
    }
  }

  // Sync: nudges add or move anchors; the map is saved shortly after.
  let syncTimer;
  function setAnchors(list) {
    anchors = list;
    if (sub) sub.sync = list;
    syncState = 'unsaved';
    clearTimeout(syncTimer);
    syncTimer = setTimeout(() => saveSync(), 600);
  }
  async function saveSync(keepalive = false) {
    if (!sub) return;
    clearTimeout(syncTimer);
    syncState = 'saving';
    try {
      await api.put(`/api/subtitles/${enc(videoId)}/sync`, { file: sub.file, anchors }, { keepalive });
      syncState = 'saved';
    } catch (e) {
      syncState = 'not saved: ' + e.message;
    }
  }
  function onNudge(delta) {
    setAnchors(nudge(anchors, el ? el.currentTime * 1000 : nowMs, delta));
  }
  async function onExport() {
    if (!sub) return;
    exportState = { busy: true, message: '' };
    try {
      if (syncState !== 'saved') await saveSync();
      const r = await api.post(`/api/subtitles/${enc(videoId)}/export`, { file: sub.file });
      video = await api.get('/api/videos/' + enc(videoId));
      await showSubtitle(video.subtitles.find((s) => s.file === sub.file) || chosen(video, language));
      exportState = { busy: false, message: (locale() === 'en' && r.message) || t('sync.exported') };
    } catch (e) {
      exportState = { busy: false, message: t('sync.export-failed', { why: e.message }) };
    }
  }

  // Find more: live when the server is online, else queued for ingest.
  async function onFind(l) {
    findState = { busy: true, message: '' };
    try {
      const r = await api.post(`/api/subtitles/${enc(videoId)}/requests`, { language: l });
      const fresh = await api.get('/api/videos/' + enc(videoId));
      video.subtitles = fresh.subtitles;
      video.subtitle_choice = fresh.subtitle_choice;
      video.subtitle_requests = fresh.subtitle_requests;
      // The one showing may have been removed (it was another title's).
      if (language === l && !video.subtitles.some((s) => s.file === sub?.file)) await showSubtitle(chosen(video, l));
      findState = { busy: false, message: (locale() === 'en' && r.message) || (r.status === 'done' ? t('subs.find-done') : t('subs.find-queued')) };
    } catch (e) {
      findState = { busy: false, message: e.message };
    }
  }

  // This profile's style, saved shortly after the last change.
  let styleTimer;
  function onStyle(change) {
    style = { ...style, ...change };
    clearTimeout(styleTimer);
    styleTimer = setTimeout(async () => {
      try {
        const p = await api.put(`/api/profiles/${pid}/subtitle-style`, style);
        choose(p);
      } catch (e) {
        error = e.message;
      }
    }, 400);
  }

  // Audio: saved per profile; switched where the browser can.
  function applyAudio() {
    const tracks = el?.audioTracks;
    if (!tracks || tracks.length < 2) return;
    for (let i = 0; i < tracks.length; i++) tracks[i].enabled = i === video.audio.findIndex((a) => a.index === audio);
  }
  async function onAudio(i) {
    audio = i;
    applyAudio();
    try {
      await api.put(`/api/audio/${enc(videoId)}`, { track: i });
    } catch (e) {
      error = e.message;
    }
  }

  const back = $derived(video ? links.title(video.title_id) : links.home());
</script>

<svelte:window onkeydown={key} />

<div class="player" class:idle class:with-panel={panel || info} bind:this={stage} onmousemove={wake} ontouchstart={wake} role="presentation">
  <div class="stage" onwheel={wheel}>
    {#if video}
      <!-- svelte-ignore a11y_media_has_caption: openkino draws its own subtitles -->
      <video bind:this={el} src={video.url} preload="auto" playsinline onloadedmetadata={onMeta} ontimeupdate={onTime}
        onplay={() => { playing = true; ended = false; wake(); }} onpause={() => { playing = false; save(); wake(); }}
        onended={onEnded} onclick={clickPicture} ondblclick={doubleClickPicture}></video>
      <SubtitleOverlay cues={showing} {style} lang={language} raised={!idle} />
    {/if}

    <div class="hud top">
      <a class="icon" href={back} onclick={backLink} aria-label={t('watch.back')}>
        <svg class="flip-rtl" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M15 5l-7 7 7 7"></path></svg>
      </a>
      <span class="name">{title?.title ?? ''}</span>
      {#if video?.episode}<span class="muted">{episodeName(video.episode)}</span>{:else if title?.year}<span class="muted">{title.year}</span>{/if}
    </div>

    {#if volumeNote}<div class="volume-note" role="status">{volumeNote}</div>{/if}
    {#if error}<p class="error banner" role="alert">{error}</p>{/if}
    {#if blocked || ended}
      <div class="center">
        {#if ended && video?.rate_id && session.profile?.keep_history}
          <div class="how" data-how>
            <span>{t('rate.how')}</span>
            <Rate id={video.rate_id} value={video.my_rating} size={30} onchange={(n) => (video.my_rating = n)} />
          </div>
        {/if}
        {#if ended && next}
          <a class="btn primary big" href={links.watch(next.video_id)} data-replace>{upNextReason(next)}</a>
        {/if}
        <button class="play-big" onclick={toggle} aria-label={ended ? t('watch.again') : t('play')}>
          <svg width="40" height="40" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>
        </button>
      </div>
    {/if}

    <!-- Left to right in every language, like the timeline: back is left. -->
    <div class="hud bottom" dir="ltr">
      <div class="timeline">
        <span class="t">{clock(nowMs)}</span>
        <input type="range" min="0" max={durMs || 1} step="100" value={nowMs} oninput={seek} aria-label={t('watch.position')} />
        <span class="t">-{clock(Math.max(0, durMs - nowMs))}</span>
      </div>
      <div class="buttons">
        <button class="icon" onclick={() => skip(-10)} aria-label={t('watch.back-10')}>
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 12a8 8 0 1 0 3-6.2M4 4v4h4"></path></svg>
        </button>
        <button class="icon main" onclick={toggle} aria-label={playing ? t('watch.pause') : t('play')}>
          {#if playing}
            <svg width="22" height="22" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="4" width="4" height="16"></rect><rect x="14" y="4" width="4" height="16"></rect></svg>
          {:else}
            <svg width="22" height="22" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>
          {/if}
        </button>
        <button class="icon" onclick={() => skip(10)} aria-label={t('watch.forward-10')}>
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M20 12a8 8 0 1 1-3-6.2M20 4v4h-4"></path></svg>
        </button>
        <div class="volume">
          <button class="icon" onclick={toggleMute} aria-label={muted ? t('watch.unmute') : t('watch.mute')} aria-pressed={muted}>
            <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
              <path d="M4 9v6h4l5 4V5L8 9z"></path>
              {#if muted || volume === 0}<path d="M17 9l5 6M22 9l-5 6"></path>
              {:else}<path d="M16.5 8.5a5 5 0 0 1 0 7"></path>{#if volume > 0.5}<path d="M19.5 5.5a9 9 0 0 1 0 13"></path>{/if}{/if}
            </svg>
          </button>
          <input type="range" min="0" max="1" step="0.05" value={muted ? 0 : volume} aria-label={t('watch.volume')}
            oninput={(e) => setVolume(Number(e.currentTarget.value))} />
        </div>
        <div class="grow"></div>
        <button class="btn ghost" onclick={() => openInfo(!info)} aria-expanded={info} title={t('watch.info-hint')}>{t('watch.info')}</button>
        <button class="btn ghost accent" onclick={() => openPanel(!panel)} aria-expanded={panel}>{t('player.audio-and-subs')}</button>
        <button class="icon" onclick={openCopy} aria-label={t('copy.button')} title={t('copy.button')} data-copy-to={video?.id}>
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><rect x="8" y="2" width="8" height="6" rx="1"></rect><rect x="6" y="8" width="12" height="14" rx="2"></rect></svg>
        </button>
        <button class="icon" onclick={fullscreen} aria-label={t('watch.full-screen')}>
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"></path></svg>
        </button>
      </div>
    </div>
  </div>

  {#if panel && video}
    <PlayerPanel {video} {language} {sub} {anchors} {nowMs} {style} {audio} {syncState} {findState} {exportState}
      onlanguage={setLanguage} onversion={setVersion} onnudge={onNudge} onanchors={setAnchors} onexport={onExport}
      onfind={onFind} onstyle={onStyle} onaudio={onAudio} onclose={() => (panel = false)} />
  {/if}
  {#if info && video}
    <InfoDrawer {video} {title} {episode} onclose={() => (info = false)} />
  {/if}
</div>
{#if copying && video}
  <CopyDialog id={video.id} what={copyName} subLang={language} onclose={() => (copying = false)} />
{/if}

<style>
  /* Below the top bar, which stays; full screen covers it (the browser's
     own :fullscreen style puts the player at the screen's edges). */
  .player { position: fixed; inset: var(--top-bar, 0px) 0 0 0; display: flex; background: #000; color: var(--text); }
  .stage { position: relative; flex: 1; min-width: 0; overflow: hidden; }
  video { width: 100%; height: 100%; object-fit: contain; display: block; background: #000; }
  .hud { position: absolute; inset-inline: 0; transition: opacity 0.3s; }
  .idle { cursor: none; }
  .volume-note {
    position: absolute; top: 72px; left: 50%; transform: translateX(-50%); pointer-events: none;
    padding: 8px 16px; border-radius: 999px; background: rgba(0, 0, 0, 0.7); font-size: 15px; font-weight: 600;
  }
  .idle .hud { opacity: 0; pointer-events: none; }
  .top { top: 0; display: flex; align-items: center; gap: 14px; padding: 18px 24px; background: linear-gradient(rgba(0, 0, 0, 0.7), transparent); }
  .name { font-family: var(--display); font-size: 20px; font-weight: 600; }
  .bottom { bottom: 0; padding: 16px 24px 20px; display: flex; flex-direction: column; gap: 8px; background: linear-gradient(transparent, rgba(0, 0, 0, 0.8) 40%); }
  .timeline { display: flex; align-items: center; gap: 14px; font-size: 13px; color: var(--soft); }
  .timeline input { flex: 1; accent-color: var(--accent); min-height: 32px; }
  .t { font-variant-numeric: tabular-nums; min-width: 56px; }
  .t:last-child { text-align: right; }
  .buttons { display: flex; align-items: center; gap: 8px; }
  .grow { flex: 1; }
  .volume { display: flex; align-items: center; }
  .volume input { width: 100px; accent-color: var(--accent); min-height: 32px; }
  .icon {
    width: 48px; height: 48px; border: 0; border-radius: 8px; background: transparent; color: var(--text);
    display: inline-flex; align-items: center; justify-content: center;
  }
  .icon:hover { background: rgba(255, 255, 255, 0.12); color: var(--text); }
  .icon.main { width: 56px; height: 56px; border-radius: 50%; background: var(--accent); color: var(--on-accent); }
  .icon.main:hover { background: var(--accent); filter: brightness(1.08); color: var(--on-accent); }
  .accent { border-color: var(--accent); color: var(--accent); }
  .center { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 20px; pointer-events: none; }
  .center > * { pointer-events: auto; }
  .how {
    display: flex; flex-direction: column; align-items: center; gap: 10px; padding: 16px 22px; border-radius: 16px;
    background: rgba(0, 0, 0, 0.6); color: #fff; font-size: 18px; font-weight: 600;
  }
  .play-big {
    width: 96px; height: 96px; border: 0; border-radius: 50%; background: var(--accent); color: var(--on-accent);
    display: flex; align-items: center; justify-content: center; box-shadow: 0 4px 24px rgba(0, 0, 0, 0.6);
  }
  .big { min-height: 52px; font-size: 17px; }
  /* Phones: the panel is a sheet under the video. */
  @media (max-width: 720px) {
    .player { flex-direction: column; }
    .stage { flex: 1 1 45%; min-height: 0; }
    .player :global(.panel) { width: 100%; height: auto; flex: 1 1 55%; border-inline-start: 0; border-top: 1px solid var(--border); padding: 16px; }
    .top { padding: 10px 12px; }
    .bottom { padding: 10px 12px 12px; }
    .timeline { gap: 8px; }
    .t { min-width: 40px; }
    .buttons { gap: 4px; }
    .buttons .btn { padding: 0 12px; }
    .volume input { display: none; }
  }
  .banner { position: absolute; top: 80px; inset-inline: 24px; margin: 0; padding: 10px 14px; border-radius: 8px; background: rgba(0, 0, 0, 0.75); }
</style>
