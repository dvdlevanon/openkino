<script>
  // A person's ways in, under their name: their journeys (watch their
  // films in order: Start or Continue right here) and their shelves (the
  // collection: how full, what is missing). Posters, not the photo, which
  // the page already shows.
  import Collage from './Collage.svelte';
  import Frame from './Frame.svelte';
  import Stars from './Stars.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { navigate } from '../lib/router.svelte.js';
  import { t } from '../lib/i18n.js';
  import { journeyReason, shelfReason } from '../lib/words.js';
  let { data } = $props();
  let busy = $state(false);
  let error = $state('');

  async function start(j) {
    busy = true;
    try {
      const x = await api.post('/api/journeys/' + encodeURIComponent(j.id) + '/start');
      if (x.next) navigate(links.play(x.next));
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
</script>

{#if data && (data.journeys.length || data.shelves.length)}
  <div class="paths" data-paths>
    {#each data.journeys as j (j.id)}
      <div class="path" data-journey={j.id}>
        <a class="pic" href={links.journey(j.id)} aria-label={journeyReason(j)}>
          <Frame kind="journey" small fill={j.started ? j.seen / Math.max(1, j.count) : null}>
            <Collage posters={j.posters} label={journeyReason(j)} />
          </Frame>
        </a>
        <div class="words">
          <span class="tag">{t('links.journey')}</span>
          <a class="what" href={links.journey(j.id)}>{journeyReason(j)}</a>
          {#if j.started}
            <span class="mine">{j.finished ? t('journeys.finished') : t('journeys.progress', { seen: j.seen, count: j.count })}</span>
          {/if}
          {#if j.started && !j.finished && j.next}
            <a class="btn primary go" href={links.play(j.next)}>
              <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg><bdi>{t('journeys.next', { title: j.next.title })}</bdi>
            </a>
          {:else if !j.started}
            <button class="btn primary go" onclick={() => start(j)} disabled={busy}>
              <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>{t('journeys.start')}
            </button>
          {/if}
        </div>
      </div>
    {/each}
    {#each data.shelves as s (s.id)}
      <a class="path" href={links.shelf(s.id)} data-shelf={s.id}>
        <span class="pic"><Frame kind="shelf" small fill={s.have / Math.max(1, s.have + s.want)} gold={s.gold} complete={s.complete}>
          <Collage posters={s.posters} label={s.label} />
        </Frame></span>
        <span class="words">
          <span class="tag">{t('links.shelf')}</span>
          <span class="what">{shelfReason(s)}</span>
          <span class="state"><Stars stars={s.stars} gold={s.gold} size={16} /> <b>{t('shelves.have', { have: s.have, total: s.have + s.want })}</b></span>
          <span class="mine">{s.complete ? t('shelves.complete') : t('shelves.missing-n', { n: s.want })}</span>
        </span>
      </a>
    {/each}
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
{/if}

<style>
  .paths { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 14px; margin-top: 8px; max-width: 760px; }
  .path {
    display: flex; gap: 14px; align-items: center; padding: 12px; border-radius: 14px;
    background: var(--surface); border: 1px solid var(--border); min-width: 0;
  }
  a.path:hover, .path:has(a:hover) { border-color: var(--accent); }
  .pic { flex: 0 0 130px; display: block; }
  .words { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .tag { font-size: 11px; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); }
  .what { font-weight: 600; font-size: 15px; line-height: 1.3; }
  a.what:hover, a.path:hover .what { color: var(--accent); }
  .state { display: flex; align-items: center; gap: 6px; font-size: 13px; }
  .mine { font-size: 13px; color: var(--accent); font-weight: 600; }
  .go { align-self: flex-start; margin-top: 4px; min-height: 36px; padding: 6px 14px; font-size: 14px; max-width: 100%; }
  .go bdi { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  @media (max-width: 720px) {
    .paths { grid-template-columns: 1fr; }
    .pic { flex-basis: 104px; }
  }
</style>
