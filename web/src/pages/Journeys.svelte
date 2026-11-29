<script>
  // Journeys: the profile's unfinished journeys, one click to their next
  // title, then a tile per kind.
  import Row from '../components/Row.svelte';
  import Poster from '../components/Poster.svelte';
  import Collage from '../components/Collage.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { t } from '../lib/i18n.js';
  import { journeyLabel } from '../lib/words.js';

  let data = $state(null);
  let error = $state('');
  api.get('/api/journeys').then((d) => (data = d)).catch((e) => (error = e.message));
</script>

<div class="page">
  <h1>{t('journeys.title')}</h1>
  <p class="muted hint">{t('journeys.hint')}</p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !data}
    {#if !error}<p class="muted" aria-busy="true">{t('loading')}</p>{/if}
  {:else}
    {#if data.continue.length}
      <Row label={t('journeys.continue')} id="journeys-continue">
        {#each data.continue as j (j.id)}
          <div class="go">
            <a class="next" href={links.play(j.next)} title={t('journeys.next', { title: j.next.title })}>
              <Poster title={j.next} />
              <span class="play" aria-hidden="true"><svg width="28" height="28" viewBox="0 0 24 24" fill="currentColor"><path d="M7 4l13 8-13 8z"></path></svg></span>
            </a>
            <a class="which" href={links.journey(j.id)}>
              <span class="name" dir="auto">{journeyLabel(j)}</span>
              <span class="sub">{t('journeys.progress', { seen: j.seen, count: j.count })} · <bdi>{j.next.title}</bdi></span>
            </a>
          </div>
        {/each}
      </Row>
    {/if}

    {#if !data.kinds.length}
      <p class="muted">{t('journeys.none')}</p>
    {:else}
      <div class="kinds">
        {#each data.kinds as k (k.kind)}
          <a class="kind" href={links.journeys(k.kind)} data-kind={k.kind}>
            <Collage posters={k.posters} label={t('journeys.kind.' + k.kind)} />
            <span class="name">{t('journeys.kind.' + k.kind)}</span>
            <span class="sub">{t('journeys.kinds', { n: k.count })}</span>
          </a>
        {/each}
      </div>
    {/if}
  {/if}
</div>

<style>
  h1 { font-size: 28px; }
  .hint { margin: 6px 0 0; max-width: 60ch; line-height: 1.5; }
  .go { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .next { position: relative; display: block; }
  .play {
    position: absolute; inset: 0; display: flex; align-items: center; justify-content: center;
    background: color-mix(in srgb, var(--bg) 35%, transparent); color: var(--text); opacity: 0; transition: opacity 0.15s;
  }
  .next:hover .play { opacity: 1; }
  .which { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .name { font-size: 15px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { font-size: 13px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .which:hover .name, .kind:hover .name { color: var(--accent); }
  .kinds { margin-top: 40px; display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 28px 24px; }
  .kind { display: flex; flex-direction: column; gap: 6px; }
  .kind .name { font-size: 20px; }
  @media (max-width: 720px) {
    .kinds { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px 14px; }
    .kind .name { font-size: 16px; }
  }
</style>
