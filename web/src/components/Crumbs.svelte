<script>
  import { t } from '../lib/i18n.js';
  // Breadcrumbs: Journeys › Directors › Quentin Tarantino. The last is
  // where you are; the others are links.
  let { items } = $props();
</script>

<nav class="crumbs" aria-label={t('journeys.path')}>
  {#each items as c, i (i)}
    {#if i > 0}<span class="sep" aria-hidden="true">›</span>{/if}
    {#if c.href}<a href={c.href}>{c.label}</a>{:else}<span aria-current="page" dir="auto">{c.label}</span>{/if}
  {/each}
</nav>

<style>
  .crumbs { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 10px; margin-bottom: 12px; font-size: 15px; color: var(--muted); }
  a { display: inline-flex; align-items: center; min-height: 44px; }
  a:hover { color: var(--accent); }
  .sep { opacity: 0.6; }
  :global([dir='rtl']) .sep { transform: scaleX(-1); }
</style>
