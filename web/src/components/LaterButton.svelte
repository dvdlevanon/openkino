<script>
  import { session } from '../lib/profile.svelte.js';
  import { isLater, setLater } from '../lib/later.svelte.js';
  import { t } from '../lib/i18n.js';
  // Puts a movie or a series on the profile's Watch later list, or takes
  // it off. "button" is a labelled button for a title's page; "icon" a
  // round bookmark over a card's poster (on hover, always on touch). The
  // guest keeps no list, so sees none.
  let { id, title = '', value = false, variant = 'button' } = $props();
  const on = $derived(isLater(id, value));
  let error = $state('');
  async function toggle(e) {
    e.preventDefault();
    e.stopPropagation();
    error = '';
    try {
      await setLater(id, !on);
    } catch (err) {
      error = err.message;
    }
  }
  const label = $derived(on ? t('later.remove', { title }) : t('later.add', { title }));
</script>

{#if session.profile?.keep_history}
  {#if variant === 'icon'}
    <button class="mark" class:on onclick={toggle} aria-pressed={on} aria-label={label} title={error || label} data-later={id}>
      <svg width="18" height="18" viewBox="0 0 24 24" fill={on ? 'currentColor' : 'none'} stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><path d="M6 3h12v18l-6-4.5L6 21z"></path></svg>
    </button>
  {:else}
    <button class="btn later" class:on onclick={toggle} aria-pressed={on} aria-label={label} data-later={id}>
      <svg width="18" height="18" viewBox="0 0 24 24" fill={on ? 'currentColor' : 'none'} stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><path d="M6 3h12v18l-6-4.5L6 21z"></path></svg>
      {on ? t('later.on') : t('later.short')}
    </button>
    {#if error}<span class="error" role="alert">{error}</span>{/if}
  {/if}
{/if}

<style>
  .later { display: inline-flex; align-items: center; gap: 8px; }
  .later.on { color: var(--accent); border-color: var(--accent); }
  /* Over a card's poster, at its start corner: shown on hover, and on a
     card already on the list; always on touch screens. */
  .mark {
    position: absolute; top: 8px; inset-inline-start: 8px; z-index: 1; width: 40px; height: 40px; padding: 0;
    display: inline-flex; align-items: center; justify-content: center; border-radius: 50%;
    border: 1px solid rgba(255, 255, 255, 0.18); background: rgba(10, 10, 14, 0.72); color: #fff;
    backdrop-filter: blur(6px); opacity: 0; transform: scale(0.85);
    transition: opacity var(--dur) var(--ease), transform var(--dur) var(--ease), background var(--dur-fast);
  }
  .mark.on { opacity: 1; transform: scale(1); color: var(--accent); }
  :global(.tcard:hover) .mark, .mark:focus-visible { opacity: 1; transform: scale(1); }
  .mark:hover { background: var(--accent); border-color: var(--accent); color: var(--on-accent); }
  .mark:active { transform: scale(0.9); }
  @media (hover: none) and (pointer: coarse) {
    .mark { opacity: 1; transform: none; }
  }
</style>
