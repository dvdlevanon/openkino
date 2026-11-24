<script>
  // The subtitle searches waiting to run: languages a download quota or an
  // outage left pending, and "find more" made without internet. subs.sh
  // runs them, oldest first.
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { src, tint } from '../lib/format.js';
  import { languageName } from '../lib/catalog.js';
  import { t, locale } from '../lib/i18n.js';

  let queue = $state(null);
  let error = $state('');
  api.get('/api/subtitle-queue').then((q) => (queue = q)).catch((e) => (error = e.message));

  const name = (it) => (it.episode ? t('subsqueue.episode', { title: it.title, s: it.season, e: it.episode }) : it.title);
  const when = (at) => new Date(at).toLocaleString(locale(), { dateStyle: 'medium', timeStyle: 'short' });
  const link = (it) => (it.episode ? links.page(it.title_id, it.video_id) : links.title(it.title_id));
</script>

<p class="muted intro">{t('subsqueue.intro-1')} <code>subs.sh</code> {t('subsqueue.intro-2')}</p>
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if !queue}
  {#if !error}<p class="muted" aria-busy="true">{t('loading')}</p>{/if}
{:else if !queue.items.length}
  <p class="muted">{t('subsqueue.empty')}</p>
{:else}
  <p class="summary">{t('subsqueue.waiting', { n: queue.items.length })}</p>
  <ol>
    {#each queue.items as it, i (it.id)}
      <li>
        <span class="n muted">{i + 1}</span>
        <a class="thumb" href={link(it)} style:background-color={tint(it.title_id)}
          style:background-image={it.poster ? `url(${src(it.poster, 200)})` : undefined} aria-label={name(it)}></a>
        <span class="text">
          <a class="t" href={link(it)}><bdi>{name(it)}</bdi></a>
          <span class="muted">{languageName(it.language)} · {t('subsqueue.since', { when: when(it.requested_at) })}</span>
          {#if it.message}<span class="why"><bdi>{it.message}</bdi></span>{/if}
        </span>
      </li>
    {/each}
  </ol>
{/if}

<style>
  .intro { max-width: 720px; margin-bottom: 20px; }
  .summary { margin-bottom: 12px; }
  ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 16px; padding: 10px; border-radius: 12px; }
  li:hover { background: var(--surface-2); }
  .n { width: 28px; text-align: end; font-variant-numeric: tabular-nums; }
  .thumb { flex: 0 0 48px; height: 72px; border-radius: 6px; background-size: cover; background-position: center; }
  .text { flex: 1 1 240px; display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .t { font-weight: 600; font-size: 16px; }
  .text .muted, .why { font-size: 13px; }
  .why { color: var(--muted); overflow-wrap: anywhere; }
</style>
