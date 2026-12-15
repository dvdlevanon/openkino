<script>
  import Rate from '../components/Rate.svelte';
  import { api } from '../lib/api.js';
  import Empty from '../components/Empty.svelte';
  import { episodeName } from '../lib/words.js';
  import { links } from '../lib/paths.js';
  import { session } from '../lib/profile.svelte.js';
  import { percent, status, meta, src, tint, day } from '../lib/format.js';
  import { t } from '../lib/i18n.js';

  let items = $state(null);
  let error = $state('');
  api.get('/api/history').then((h) => (items = h)).catch((e) => (error = e.message));
</script>

<div class="page">
  <h1>{t('nav.history')}</h1>
  {#if !session.profile.keep_history}
    <Empty icon="clock" title={t('history.none-kept', { name: session.profile.name })} hint={t('empty.own-profile')} />
  {:else if error}
    <p class="error" role="alert">{error}</p>
  {:else if !items}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {:else if !items.length}
    <Empty icon="clock" title={t('history.empty')} hint={t('history.empty-hint')} />
  {:else}
    <ol>
      {#each items as h (h.video_id)}
        <li>
          <a href={links.page(h.title.id, h.video_id)}>
            <span class="thumb" style:background-color={tint(h.title.id)}
              style:background-image={h.title.backdrop ? `url(${src(h.title.backdrop, 640)})` : undefined}>
              <span class="bar"><span style:width="{percent(h.progress)}%"></span></span>
            </span>
            <span class="text">
              <span class="t">{h.title.title}</span>
              <span class="muted">{meta(episodeName(h.episode), h.title.year)}</span>
            </span>
            <span class="st" class:watched={h.progress.watched}>{status(h.progress) || t('history.started')}</span>
            <span class="muted date">{day(h.progress.updated_at)}</span>
          </a>
          <Rate id={h.rate_id} value={h.my_rating} compact />
        </li>
      {/each}
    </ol>
  {/if}
</div>

<style>
  h1 { font-size: 28px; margin-bottom: 24px; }
  li { display: flex; align-items: center; gap: 8px; border-radius: 12px; }
  li:hover { background: var(--surface-2); }
  li a { flex: 1; min-width: 0; }
  li > :global(.rate) { margin-inline-end: 10px; }
  ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  a { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 20px; padding: 10px; border-radius: 12px; }
  a:hover { color: inherit; }
  .thumb {
    flex: 0 0 160px; height: 90px; border-radius: 8px; background-size: cover; background-position: center;
    display: flex; flex-direction: column; justify-content: flex-end; overflow: hidden;
  }
  .thumb .bar { border-radius: 0; }
  .text { flex: 1 1 240px; display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .t { font-weight: 600; font-size: 16px; }
  .text .muted, .date { font-size: 13px; }
  .date { min-width: 110px; }
  .st { font-size: 13px; color: var(--muted); min-width: 110px; }
  .st.watched { color: var(--good); }
  @media (max-width: 720px) { .thumb { flex-basis: 112px; height: 63px; } }
</style>
