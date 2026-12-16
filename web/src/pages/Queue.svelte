<script>
  // The queues: the encode queue (videos placed in the library before
  // their AV1 encode, in the order encode.sh takes them; anyone can reorder
  // it, the encodes run only from encode.sh), and the subtitle searches
  // subs.sh runs (?show=subtitles).
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { src, tint, meta } from '../lib/format.js';
  import { move, duration, size } from '../lib/queue.js';
  import { t } from '../lib/i18n.js';
  import { spokenName } from '../lib/words.js';
  import { router } from '../lib/router.svelte.js';
  import SubsQueue from '../components/SubsQueue.svelte';
  import CopyList from '../components/CopyList.svelte';
  import { refresh as refreshCopies } from '../lib/copies.svelte.js';

  const subs = $derived(router.query.get('show') === 'subtitles');
  const copying = $derived(router.query.get('show') === 'copies');
  refreshCopies();

  let queue = $state(null);
  let error = $state('');
  let saving = $state(false);

  async function load() {
    try {
      queue = await api.get('/api/encode-queue');
    } catch (e) {
      error = e.message;
    }
  }
  load();

  async function save(ids) {
    error = '';
    saving = true;
    try {
      queue = await api.put('/api/encode-queue', { video_ids: ids });
    } catch (e) {
      error = e.message;
      await load();
    } finally {
      saving = false;
    }
  }
  const ids = () => queue.items.map((it) => it.video_id);
  const total = $derived(queue ? queue.items.reduce((n, it) => n + (it.estimate_ms || 0), 0) : 0);
  const running = (it) => queue.running?.video_id === it.video_id;
</script>

<div class="page">
  <h1>{t('queues.title')}</h1>
  <nav class="tabs" aria-label={t('queues.title')}>
    <a class="pill" href={links.queue()} aria-current={subs || copying ? undefined : 'page'}>{t('queue.title')}</a>
    <a class="pill" href={links.queue('subtitles')} aria-current={subs ? 'page' : undefined}>{t('subsqueue.title')}</a>
    <a class="pill" href={links.queue('copies')} aria-current={copying ? 'page' : undefined}>{t('copy.menu')}</a>
  </nav>
  {#if subs}
    <SubsQueue />
  {:else if copying}
    <div class="copies"><CopyList /></div>
  {:else}
  <p class="muted intro">{t('queue.intro-1')} <code>encode.sh</code> {t('queue.intro-2')}</p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !queue}
    {#if !error}<p class="muted" aria-busy="true">{t('loading')}</p>{/if}
  {:else if !queue.items.length}
    <p class="muted">{t('queue.empty')}</p>
  {:else}
    <p class="summary">
      {t('queue.waiting', { n: queue.items.length })}{#if total}{t('queue.total', { time: duration(total) })}{/if}
    </p>
    <ol>
      {#each queue.items as it, i (it.video_id)}
        <li class:now={running(it)}>
          <span class="n muted">{i + 1}</span>
          <a class="thumb" href={links.title(it.title_id)} style:background-color={tint(it.title_id)}
            style:background-image={it.poster ? `url(${src(it.poster, 200)})` : undefined} aria-label={spokenName(it.title)}></a>
          <span class="text">
            <a class="t" href={links.title(it.title_id)}>{spokenName(it.title)}</a>
            <span class="muted">{meta(`${it.codec} ${it.width}×${it.height}`, duration(it.duration_ms), size(it.size_bytes), it.estimate_ms && t('queue.estimate', { time: duration(it.estimate_ms) }))}</span>
            {#if running(it)}
              <span class="enc">{t('queue.now', { n: Math.round(queue.running.percent) })}{#if queue.running.eta_ms}, {t('time.left', { time: duration(queue.running.eta_ms) })}{/if}</span>
            {/if}
          </span>
          <span class="moves">
            <button class="btn ghost" disabled={saving || i === 0} onclick={() => save(move(ids(), i, -i))} aria-label={t('queue.top-label', { title: spokenName(it.title) })}>{t('queue.top')}</button>
            <button class="btn ghost" disabled={saving || i === 0} onclick={() => save(move(ids(), i, -1))} aria-label={t('queue.up-label', { title: spokenName(it.title) })}>↑</button>
            <button class="btn ghost" disabled={saving || i === queue.items.length - 1} onclick={() => save(move(ids(), i, 1))} aria-label={t('queue.down-label', { title: spokenName(it.title) })}>↓</button>
          </span>
        </li>
      {/each}
    </ol>
  {/if}
  {/if}
</div>

<style>
  h1 { font-size: 28px; margin-bottom: 16px; }
  .tabs { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 20px; }
  .tabs .pill { display: inline-flex; align-items: center; }
  .tabs .pill[aria-current='page'] { background: var(--accent); border-color: var(--accent); color: var(--on-accent); }
  .intro { max-width: 720px; margin-bottom: 20px; }
  .summary { margin-bottom: 12px; }
  ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 16px; padding: 10px; border-radius: 12px; }
  li:hover { background: var(--surface-2); }
  li.now { background: var(--surface); }
  .n { width: 28px; text-align: end; font-variant-numeric: tabular-nums; }
  .thumb { flex: 0 0 48px; height: 72px; border-radius: 6px; background-size: cover; background-position: center; }
  .text { flex: 1 1 240px; display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .t { font-weight: 600; font-size: 16px; }
  .text .muted { font-size: 13px; }
  .enc { font-size: 13px; color: var(--good); }
  .moves { display: flex; gap: 6px; }
  .moves .btn { min-width: 44px; min-height: 44px; }
  .copies { max-width: 640px; }
</style>
