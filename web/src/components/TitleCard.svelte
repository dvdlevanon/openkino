<script>
  import Poster from './Poster.svelte';
  import { percent } from '../lib/format.js';
  import { links } from '../lib/paths.js';
  import { t } from '../lib/i18n.js';
  // A poster card in a row or grid. href defaults to the title's page.
  let { title, href, sub = '', note = '', progress = title.progress, showProgress = false } = $props();
  const to = $derived(href || links.title(title.id));
</script>

<a class="card" href={to} title={title.title}>
  <Poster {title} />
  {#if showProgress && progress}
    <div class="bar" aria-label={t('card.watched-percent', { n: percent(progress) })}><span style:width="{percent(progress)}%"></span></div>
  {/if}
  <span class="name" dir="auto">{title.title}</span>
  {#if sub}<span class="sub">{sub}</span>{/if}
  {#if note}<span class="note">{note}</span>{/if}
</a>

<style>
  .card { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .card :global(.poster) { transition: transform 0.15s; }
  .card:hover :global(.poster) { transform: scale(1.03); }
  .name { font-size: 14px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { font-size: 13px; color: var(--muted); }
  .note { font-size: 12px; color: var(--accent); }
  .card:hover .name { color: var(--accent); }
</style>
