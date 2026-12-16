<script>
  import Poster from './Poster.svelte';
  import LaterButton from './LaterButton.svelte';
  import { percent } from '../lib/format.js';
  import { links } from '../lib/paths.js';
  import { simple } from '../lib/profile.svelte.js';
  import { t } from '../lib/i18n.js';
  // A poster card in a row or grid. href defaults to the title's page.
  // bookmark: its Watch later mark over the poster (off on the lists' own
  // rows, whose cards have a ✕; simple mode has no such list).
  let { title, href, sub = '', note = '', progress = title.progress, showProgress = false, bookmark = true } = $props();
  const to = $derived(href || links.title(title.id));
</script>

<div class="tcard">
<a class="card" href={to} title={title.title}>
  <Poster {title} />
  {#if showProgress && progress}
    <div class="bar" aria-label={t('card.watched-percent', { n: percent(progress) })}><span style:width="{percent(progress)}%"></span></div>
  {/if}
  <span class="name" dir="auto">{title.title}</span>
  {#if sub}<span class="sub">{sub}</span>{/if}
  {#if note}<span class="note">{note}</span>{/if}
</a>
{#if bookmark && !simple()}<LaterButton id={title.id} title={title.title} value={title.later} variant="icon" />{/if}
</div>

<style>
  .tcard { position: relative; min-width: 0; }
  .card { display: flex; flex-direction: column; gap: 8px; min-width: 0; border-radius: var(--radius); }
  .card :global(.poster) {
    box-shadow: 0 4px 14px rgba(0, 0, 0, 0.35), inset 0 0 0 1px rgba(255, 255, 255, 0.06);
    transition: transform var(--dur) var(--ease), box-shadow var(--dur) var(--ease);
  }
  /* The poster lifts towards the mouse, ringed in the accent; a press
     pushes it back. */
  .card:hover :global(.poster) {
    transform: translateY(-4px) scale(1.03);
    box-shadow: var(--shadow-card), 0 0 0 2px var(--accent);
  }
  .card:active :global(.poster) { transform: scale(0.98); transition-duration: var(--dur-fast); }
  .card:focus-visible { outline: none; }
  .card:focus-visible :global(.poster) { box-shadow: 0 0 0 3px var(--accent); }
  .bar { margin-top: -2px; }
  .name {
    font-size: 15px; font-weight: 600; line-height: 1.3; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
    transition: color var(--dur) var(--ease);
  }
  .sub { font-size: 13px; color: var(--muted); margin-top: -4px; }
  .note { font-size: 12px; color: var(--accent); }
  .card:hover .name { color: var(--accent); }
</style>
