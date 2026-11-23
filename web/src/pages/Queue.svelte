<script>
  // The encode queue: videos placed in the library before their AV1
  // encode, in the order encode.sh takes them. Anyone can reorder it; the
  // encodes themselves run only from encode.sh.
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { src, tint } from '../lib/format.js';
  import { move, duration, size } from '../lib/queue.js';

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
  <h1>Encode queue</h1>
  <p class="muted intro">
    Titles in the library whose video still waits for its AV1 encode. They play already where the browser can;
    <code>encode.sh</code> encodes them one at a time, from the top. Put first what you want next.
  </p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !queue}
    {#if !error}<p class="muted" aria-busy="true">Loading…</p>{/if}
  {:else if !queue.items.length}
    <p class="muted">Nothing waits for its encode.</p>
  {:else}
    <p class="summary">
      {queue.items.length} waiting{#if total}, about {duration(total)} of encoding at the last encode's speed{/if}
    </p>
    <ol>
      {#each queue.items as it, i (it.video_id)}
        <li class:now={running(it)}>
          <span class="n muted">{i + 1}</span>
          <a class="thumb" href={links.title(it.title_id)} style:background-color={tint(it.title_id)}
            style:background-image={it.poster ? `url(${src(it.poster, 200)})` : undefined} aria-label={it.title}></a>
          <span class="text">
            <a class="t" href={links.title(it.title_id)}>{it.title}</a>
            <span class="muted">{it.codec} {it.width}×{it.height} · {duration(it.duration_ms)} · {size(it.size_bytes)}{#if it.estimate_ms} · encode ~{duration(it.estimate_ms)}{/if}</span>
            {#if running(it)}
              <span class="enc">Encoding now: {Math.round(queue.running.percent)}%{#if queue.running.eta_ms}, {duration(queue.running.eta_ms)} left{/if}</span>
            {/if}
          </span>
          <span class="moves">
            <button class="btn ghost" disabled={saving || i === 0} onclick={() => save(move(ids(), i, -i))} aria-label="Move {it.title} to the top">Top</button>
            <button class="btn ghost" disabled={saving || i === 0} onclick={() => save(move(ids(), i, -1))} aria-label="Move {it.title} up">↑</button>
            <button class="btn ghost" disabled={saving || i === queue.items.length - 1} onclick={() => save(move(ids(), i, 1))} aria-label="Move {it.title} down">↓</button>
          </span>
        </li>
      {/each}
    </ol>
  {/if}
</div>

<style>
  h1 { font-size: 28px; margin-bottom: 12px; }
  .intro { max-width: 720px; margin-bottom: 20px; }
  .summary { margin-bottom: 12px; }
  ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 16px; padding: 10px; border-radius: 12px; }
  li:hover { background: var(--surface-2); }
  li.now { background: var(--surface); }
  .n { width: 28px; text-align: right; font-variant-numeric: tabular-nums; }
  .thumb { flex: 0 0 48px; height: 72px; border-radius: 6px; background-size: cover; background-position: center; }
  .text { flex: 1 1 240px; display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .t { font-weight: 600; font-size: 16px; }
  .text .muted { font-size: 13px; }
  .enc { font-size: 13px; color: var(--good); }
  .moves { display: flex; gap: 6px; }
  .moves .btn { min-width: 44px; min-height: 44px; }
</style>
