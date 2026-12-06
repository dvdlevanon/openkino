<script>
  import { nameThisPage } from '../lib/pagetitle.svelte.js';
  // A journey: why it exists, one big button (Start, Continue or Start
  // again), then the road of its titles in order, each marked seen this
  // time or watched before.
  import Road from '../components/Road.svelte';
  import Collage from '../components/Collage.svelte';
  import Frame from '../components/Frame.svelte';
  import Crumbs from '../components/Crumbs.svelte';
  import Links from '../components/Links.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { navigate } from '../lib/router.svelte.js';
  import { t, has } from '../lib/i18n.js';
  import { journeyLabel, journeyReason, groupName } from '../lib/words.js';

  let { id } = $props();
  const path = $derived('/api/journeys/' + encodeURIComponent(id));

  let j = $state(null);
  let error = $state('');
  let busy = $state(false);
  $effect(() => {
    const p = path;
    j = null;
    error = '';
    api.get(p).then((x) => (j = x)).catch((e) => (error = e.status === 404 ? t('journeys.missing') : e.message));
  });

  const label = $derived(j ? journeyLabel(j) : '');
  $effect(() => nameThisPage(label));
  const kindName = $derived(j && has('journeys.kind.' + j.kind) ? t('journeys.kind.' + j.kind) : j?.kind);
  const crumbs = $derived(j ? [
    { label: t('journeys.title'), href: links.journeys() },
    { label: kindName, href: links.journeys(j.kind) },
    ...(j.group ? [{ label: groupName(j.kind, j.group), href: links.journeys(j.kind, j.group) }] : []),
    { label },
  ] : [{ label: t('journeys.title'), href: links.journeys() }]);

  // Start (or Start again) begins the journey and plays its first title;
  // Continue plays the next.
  async function start() {
    busy = true;
    try {
      j = await api.post(path + '/start');
      if (j.next) navigate(links.play(j.next));
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
  async function leave() {
    busy = true;
    try {
      j = await api.del(path + '/start');
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="page">
  <Crumbs items={crumbs} />
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if j}
    <header class="top">
      <div class="pic" class:portrait={!!j.args?.person_id}><Frame kind="journey" fill={j.started ? j.seen / Math.max(1, j.count) : null}><Collage posters={j.posters} photo={j.photo} {label} portrait={!!j.args?.person_id} /></Frame></div>
      <div class="words">
        <h1 dir="auto">{label}</h1>
        <p class="muted">{journeyReason(j)}</p>
        {#if j.args?.person_id}<a class="who" href={links.person(j.args.person_id)} data-person-link>{t('links.person', { name: j.args.person })}</a>{/if}
        {#if j.started}
          <p class="mine">{j.finished ? t('journeys.finished') : t('journeys.progress', { seen: j.seen, count: j.count })}</p>
        {/if}
        <div class="actions">
          {#if !j.started}
            <button class="btn primary big" onclick={start} disabled={busy}>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>{t('journeys.start')}
            </button>
          {:else if j.finished}
            <button class="btn primary big" onclick={start} disabled={busy}>{t('journeys.again')}</button>
          {:else}
            <a class="btn primary big" href={links.play(j.next)}>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg><bdi>{t('journeys.next', { title: j.next.title })}</bdi>
            </a>
            <button class="btn ghost" onclick={start} disabled={busy}>{t('journeys.again')}</button>
          {/if}
          {#if j.started}<button class="btn ghost" onclick={leave} disabled={busy}>{t('journeys.leave')}</button>{/if}
        </div>
      </div>
    </header>

    <Road steps={j.titles} finished={j.finished} />
    {#if j.args?.person_id}<Links url={'/api/people/' + encodeURIComponent(j.args.person_id) + '/links'} notJourney={j.id} />{/if}
  {:else if !error}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {/if}
</div>

<style>
  .top { display: flex; flex-wrap: wrap; gap: 28px; align-items: flex-end; }
  .pic { width: 280px; max-width: 100%; }
  .pic.portrait { width: 200px; }
  .words { flex: 1 1 320px; display: flex; flex-direction: column; gap: 10px; }
  h1 { font-size: clamp(28px, 4vw, 44px); line-height: 1.05; }
  .words p { margin: 0; }
  .mine { color: var(--accent); font-weight: 600; }
  .who { align-self: flex-start; font-size: 14px; color: var(--muted); text-decoration: underline; text-underline-offset: 3px; }
  .who:hover { color: var(--accent); }
  .actions { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 6px; }
  .big { min-height: 52px; font-size: 16px; }
  @media (max-width: 720px) {
    .pic { width: 100%; }
    .pic.portrait { width: 160px; }
  }
</style>
