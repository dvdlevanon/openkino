<script>
  // The top bar's copies button: shown once a copy to a drive was started
  // (on a phone, only while one runs or after one failed: the bar has no
  // room); a ring fills as the running copy goes. A click lists the copies.
  import { onMount } from 'svelte';
  import CopyList from './CopyList.svelte';
  import { copies, refresh, busy, fraction } from '../lib/copies.svelte.js';
  import { t } from '../lib/i18n.js';
  import { spokenName } from '../lib/words.js';

  let open = $state(false);
  let box = $state();
  onMount(refresh);
  const running = $derived(copies.list.find((c) => c.status === 'running'));
  const ring = $derived(running ? fraction(running) : 1);
  const failed = $derived(copies.list.some((c) => c.status === 'failed'));

  function outside(e) {
    if (open && box && !box.contains(e.target)) open = false;
  }
  function key(e) {
    if (open && e.key === 'Escape') open = false;
  }
</script>

<svelte:document onclick={outside} onkeydown={key} />

{#if copies.list.length}
  <div class="copystatus" class:live={busy() || failed} bind:this={box}>
    <button class="toggle" class:on={open} class:busy={busy()} class:failed onclick={() => (open = !open)} aria-expanded={open} aria-haspopup="true"
      aria-label={t('copy.menu')} title={running ? t('copy.running', { what: spokenName(running.label), n: Math.round(ring * 100) }) : t('copy.menu')} data-copies>
      <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
        <circle class="track" cx="12" cy="12" r="10"></circle>
        <circle class="fill" cx="12" cy="12" r="10" pathLength="100" stroke-dasharray="100" stroke-dashoffset={100 - ring * 100}></circle>
        <path d="M12 7v8M8.5 11.5L12 15l3.5-3.5"></path>
      </svg>
    </button>
    {#if open}
      <div class="drawer" role="dialog" aria-label={t('copy.menu')}>
        <p class="head">{t('copy.menu')}</p>
        <CopyList />
      </div>
    {/if}
  </div>
{/if}

<style>
  .copystatus { position: relative; }
  .toggle {
    display: inline-flex; width: 46px; height: 46px; border-radius: 14px; align-items: center; justify-content: center;
    border: 0; background: transparent; color: var(--muted);
    transition: color var(--dur) var(--ease), background var(--dur) var(--ease), transform var(--dur-fast) var(--ease);
  }
  .toggle:hover { color: var(--text); background: var(--surface-2); }
  .toggle.on, .toggle.busy { color: var(--accent); }
  .toggle.on { background: var(--accent-soft); }
  .toggle.failed { color: #e5484d; }
  .toggle:active { transform: scale(0.9); }
  .track { opacity: 0.25; }
  .fill { transform: rotate(-90deg); transform-origin: center; transition: stroke-dashoffset 400ms linear; }
  .drawer {
    position: absolute; top: calc(100% + 6px); inset-inline-end: 0; z-index: 20; width: min(380px, calc(100vw / var(--zoom, 1) - 32px));
    max-height: 60vh; overflow-y: auto; padding: 12px; background: var(--surface); border: 1px solid var(--border); border-radius: 12px;
    box-shadow: var(--shadow-pop); animation: pop var(--dur) var(--ease);
  }
  .head { margin: 2px 4px 10px; font-size: 12px; font-weight: 600; color: var(--muted); }
  @media (max-width: 720px) {
    .copystatus { position: static; }
    .drawer { inset-inline: 16px; top: 64px; width: auto; }
  }
</style>
