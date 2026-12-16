<script>
  // The copies to drives: each with its progress, a cancel (or, once over,
  // a remove) button, and what went wrong.
  import { copies, cancel, fraction } from '../lib/copies.svelte.js';
  import { size } from '../lib/queue.js';
  import { t } from '../lib/i18n.js';
  import { spokenName } from '../lib/words.js';

  let error = $state('');
  async function stop(c) {
    error = '';
    try {
      await cancel(c.id);
    } catch (e) {
      error = e.message;
    }
  }
</script>

{#if !copies.list.length}
  <p class="muted">{t('copy.none')}</p>
{:else}
  <ul class="copies">
    {#each copies.list.toReversed() as c (c.id)}
      <li data-copy={c.id} data-status={c.status}>
        <div class="row">
          <span class="label" dir="auto">{spokenName(c.label)}</span>
          <button class="x" onclick={() => stop(c)} aria-label={t(c.status === 'queued' || c.status === 'running' ? 'copy.cancel' : 'copy.remove', { what: spokenName(c.label) })}
            title={t(c.status === 'queued' || c.status === 'running' ? 'copy.cancel' : 'copy.remove', { what: spokenName(c.label) })}>✕</button>
        </div>
        <div class="bar" aria-hidden="true"><span style:width="{fraction(c) * 100}%" class:done={c.status === 'done'} class:bad={c.status === 'failed'}></span></div>
        <span class="state muted">
          {t('copy.status.' + c.status)}
          {#if c.status === 'running'} · {size(c.done_bytes)} / {size(c.total_bytes)} · {Math.round(fraction(c) * 100)}%{/if}
          {#if c.status === 'done'} · {t('copy.files', { n: c.files })} · {t('copy.safe')}{/if}
        </span>
        <span class="dir muted" dir="ltr">{c.dir}</span>
        {#if c.error}<span class="error" role="alert">{c.error}</span>{/if}
      </li>
    {/each}
  </ul>
{/if}
{#if error}<p class="error" role="alert">{error}</p>{/if}

<style>
  .copies { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 12px; }
  li { display: flex; flex-direction: column; gap: 6px; }
  .row { display: flex; align-items: center; gap: 8px; }
  .label { flex: 1; font-weight: 600; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .x {
    width: 36px; height: 36px; border: 0; border-radius: 8px; background: transparent; color: var(--muted); flex-shrink: 0;
  }
  .x:hover { color: var(--text); background: var(--surface-2); }
  .bar { height: 6px; border-radius: 3px; background: color-mix(in srgb, var(--text) 14%, transparent); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--accent); transition: width 400ms linear; }
  .bar span.done { background: var(--good, var(--accent)); }
  .bar span.bad { background: #e5484d; }
  .state, .dir { font-size: 12px; }
  .dir { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .error { font-size: 13px; }
</style>
