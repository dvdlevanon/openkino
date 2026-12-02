<script>
  // The top bar's language menu: the interface's language and the titles'
  // language, each changed at once for the active profile. (Profile
  // settings keep the same two choices.)
  import { session } from '../lib/profile.svelte.js';
  import { langs, loadLangs, current, currentUI, setLang, setUILang } from '../lib/langs.svelte.js';
  import { langLabel } from '../lib/format.js';
  import { nativeName } from '../lib/catalog.js';
  import { t } from '../lib/i18n.js';

  loadLangs();
  let open = $state(false);
  let box = $state();
  let error = $state('');
  const ui = $derived(currentUI());
  const meta = $derived(current());
  const shown = $derived(langs.ui.length > 1 || langs.metadata.length > 1);

  async function pick(set, lang) {
    error = '';
    try {
      await set(session.profile.id, lang);
      open = false;
    } catch (e) {
      error = e.message;
    }
  }
  function outside(e) {
    if (open && box && !box.contains(e.target)) open = false;
  }
  function key(e) {
    if (open && e.key === 'Escape') open = false;
  }
</script>

<svelte:document onclick={outside} onkeydown={key} />

{#if shown}
  <div class="langs" bind:this={box}>
    <button class="lang" onclick={() => (open = !open)} aria-expanded={open} aria-haspopup="true"
      title={t('langmenu.label')} aria-label={t('langmenu.label')}>
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <circle cx="12" cy="12" r="9"></circle><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"></path>
      </svg>{langLabel(ui)}
    </button>
    {#if open}
      <div class="menu" role="menu">
        {#if langs.ui.length > 1}
          <p class="head">{t('langmenu.interface')}</p>
          {#each langs.ui as l}
            <button role="menuitemradio" aria-checked={ui === l} class="item" data-ui={l} onclick={() => pick(setUILang, l)}>
              <span class="dot"></span><span lang={l}>{nativeName(l)}</span>
            </button>
          {/each}
        {/if}
        {#if langs.metadata.length > 1}
          <p class="head">{t('langmenu.titles')}</p>
          {#each langs.metadata as l}
            <button role="menuitemradio" aria-checked={meta === l} class="item" data-meta={l} onclick={() => pick(setLang, l)}>
              <span class="dot"></span><span lang={l}>{nativeName(l)}</span>
            </button>
          {/each}
        {/if}
        {#if error}<p class="error" role="alert">{error}</p>{/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .langs { position: relative; }
  .lang {
    display: inline-flex; align-items: center; gap: 6px; height: 46px; padding: 0 12px; border-radius: 14px;
    border: 0; background: transparent; color: var(--muted); font-size: 14px; font-weight: 700; cursor: pointer;
    transition: color var(--dur) var(--ease), background var(--dur) var(--ease), transform var(--dur-fast) var(--ease);
  }
  .lang:hover { color: var(--text); background: var(--surface-2); }
  .lang[aria-expanded='true'] { color: var(--accent); background: var(--accent-soft); }
  .lang:active { transform: scale(0.94); }
  .menu {
    position: absolute; top: calc(100% + 6px); inset-inline-end: 0; z-index: 20; min-width: 200px; padding: 8px;
    background: var(--surface); border: 1px solid var(--border); border-radius: 12px; box-shadow: var(--shadow-pop); animation: pop var(--dur) var(--ease);
    display: flex; flex-direction: column; gap: 2px;
  }
  .head { margin: 6px 8px 4px; font-size: 12px; font-weight: 600; color: var(--muted); }
  .item {
    display: flex; align-items: center; gap: 10px; min-height: 40px; padding: 0 10px; border: 0; border-radius: 8px;
    background: transparent; color: var(--text); font-size: 14px; text-align: start; cursor: pointer;
  }
  .item { transition: background var(--dur-fast) var(--ease); }
  .item:hover { background: var(--surface-2); }
  .dot { width: 14px; height: 14px; flex: 0 0 auto; border-radius: 50%; border: 2px solid var(--border); }
  .item[aria-checked='true'] .dot { border-color: var(--accent); background: var(--accent); }
  .error { margin: 6px 8px; font-size: 13px; }
  @media (max-width: 720px) {
    .langs { margin-inline-end: 0; flex-shrink: 0; }
    .lang { padding: 0 8px; }
  }
</style>
