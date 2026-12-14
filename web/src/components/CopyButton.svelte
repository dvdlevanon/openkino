<script>
  // "Copy to USB": opens the dialog that copies a title (a movie, a series,
  // a season or an episode) to a drive plugged into the box. "icon" is a
  // small button for an episode's row.
  import CopyDialog from './CopyDialog.svelte';
  import { t } from '../lib/i18n.js';

  let { id, season = 0, what, variant = 'button', label = '' } = $props();
  let open = $state(false);
</script>

{#if variant === 'icon'}
  <button class="btn ghost icon" onclick={() => (open = true)} aria-label={t('copy.button-label', { what })} title={t('copy.button-label', { what })} data-copy-to={id}>
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><rect x="8" y="2" width="8" height="6" rx="1"></rect><rect x="6" y="8" width="12" height="14" rx="2"></rect></svg>
  </button>
{:else}
  <button class="btn copy" onclick={() => (open = true)} aria-label={t('copy.button-label', { what })} data-copy-to={id} data-season={season || undefined}>
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><rect x="8" y="2" width="8" height="6" rx="1"></rect><rect x="6" y="8" width="12" height="14" rx="2"></rect></svg>
    {label || t('copy.button')}
  </button>
{/if}
{#if open}<CopyDialog {id} {season} {what} onclose={() => (open = false)} />{/if}

<style>
  .copy { display: inline-flex; align-items: center; gap: 8px; }
  .icon { min-width: 44px; min-height: 44px; padding: 0; display: inline-flex; align-items: center; justify-content: center; }
</style>
