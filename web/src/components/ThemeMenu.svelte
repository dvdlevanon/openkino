<script>
  // The top bar's look drawer: the UI's size (small, normal, large), then a
  // card per theme, each a small preview of its background and accent, then
  // when the on-screen keyboard opens (not on touch screens). A pick applies
  // at once and is saved in the active profile.
  import { api } from '../lib/api.js';
  import { session, choose } from '../lib/profile.svelte.js';
  import { themes, themeOf, sizes, sizeOf } from '../lib/themes.js';
  import { t } from '../lib/i18n.js';
  import { touch } from '../lib/osk.svelte.js';

  let open = $state(false);
  let box = $state();
  let error = $state('');
  const current = $derived(themeOf(session.profile));
  const size = $derived(sizeOf(session.profile));
  const keyboard = $derived(session.profile?.keyboard === 'auto' ? 'auto' : '');

  // save puts body to the profile's what (theme, ui-size, keyboard).
  async function save(what, body) {
    error = '';
    try {
      const p = await api.put(`/api/profiles/${session.profile.id}/${what}`, body);
      if (session.profile?.id === p.id) choose(p);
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

<div class="themes" bind:this={box}>
  <button class="toggle" class:on={open} onclick={() => (open = !open)} aria-expanded={open} aria-haspopup="true"
    title={t('themes.menu')} aria-label={t('themes.menu')}>
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
      <path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.7-.8 1.7-1.7 0-.5-.2-.9-.5-1.2-.3-.3-.5-.7-.5-1.2 0-.9.8-1.7 1.7-1.7H16a5 5 0 0 0 5-5c0-4-4-7.2-9-7.2z"></path>
      <circle cx="7.5" cy="11" r="1.2" fill="currentColor"></circle><circle cx="10.5" cy="7" r="1.2" fill="currentColor"></circle>
      <circle cx="15.5" cy="7.5" r="1.2" fill="currentColor"></circle>
    </svg>
  </button>
  {#if open}
    <div class="drawer" role="menu" aria-label={t('themes.menu')}>
      <p class="head">{t('sizes.label')}</p>
      <div class="sizes">
        {#each sizes as sz}
          <button role="menuitemradio" aria-checked={size === sz.id} class="size" data-size-pick={sz.id} onclick={() => save('ui-size', { size: sz.id })}>
            <span class="aa {sz.id}" aria-hidden="true">A</span>{t('sizes.' + sz.id)}
          </button>
        {/each}
      </div>
      <p class="head">{t('themes.label')}</p>
      <div class="grid">
        {#each themes as th}
          <button role="menuitemradio" aria-checked={current === th.id} class="card" data-theme-pick={th.id} onclick={() => save('theme', { theme: th.id })}>
            <span class="preview" data-theme={th.id}>
              <span class="dot"></span><span class="line"></span><span class="line short"></span>
            </span>
            <span class="name">{t('themes.' + th.id)}</span>
          </button>
        {/each}
      </div>
      {#if !touch()}
        <p class="head keyboard">{t('keyboard.label')}</p>
        <div class="sizes two">
          {#each [['', 'keyboard.button'], ['auto', 'keyboard.auto']] as [v, key]}
            <button role="menuitemradio" aria-checked={keyboard === v} class="size" data-keyboard-pick={v || 'button'} onclick={() => save('keyboard', { keyboard: v })}>
              {t(key)}
            </button>
          {/each}
        </div>
      {/if}
      {#if error}<p class="error" role="alert">{error}</p>{/if}
    </div>
  {/if}
</div>

<style>
  .themes { position: relative; }
  .toggle {
    display: inline-flex; width: 46px; height: 46px; border-radius: 14px; align-items: center; justify-content: center;
    border: 0; background: transparent; color: var(--muted);
    transition: color var(--dur) var(--ease), background var(--dur) var(--ease), transform var(--dur-fast) var(--ease);
  }
  .toggle:hover { color: var(--text); background: var(--surface-2); }
  .toggle.on { color: var(--accent); background: var(--accent-soft); }
  .toggle:active { transform: scale(0.9); }
  .drawer {
    position: absolute; top: calc(100% + 6px); inset-inline-end: 0; z-index: 20; width: min(440px, calc(100vw / var(--zoom, 1) - 32px));
    padding: 12px; background: var(--surface); border: 1px solid var(--border); border-radius: 12px;
    box-shadow: var(--shadow-pop); animation: pop var(--dur) var(--ease);
  }
  .head { margin: 2px 4px 10px; font-size: 12px; font-weight: 600; color: var(--muted); }
  .sizes { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; margin-bottom: 14px; }
  .size {
    display: flex; align-items: center; justify-content: center; gap: 8px; min-height: 44px; padding: 0 8px;
    border-radius: 10px; border: 2px solid var(--border); background: transparent; color: var(--text); font-size: 13px; font-weight: 600;
  }
  .size:hover { background: var(--surface-2); }
  .size[aria-checked='true'] { border-color: var(--accent); color: var(--accent); }
  .sizes.two { grid-template-columns: repeat(2, 1fr); margin-bottom: 0; }
  .head.keyboard { margin-top: 14px; }
  .aa { font-weight: 700; line-height: 1; }
  .aa.small { font-size: 13px; }
  .aa.normal { font-size: 17px; }
  .aa.large { font-size: 22px; }
  .grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
  .card {
    display: flex; flex-direction: column; gap: 6px; padding: 6px; border-radius: 10px; border: 2px solid transparent;
    background: transparent; color: var(--text); font-size: 13px; text-align: center;
  }
  .card:hover { background: var(--surface-2); }
  .card[aria-checked='true'] { border-color: var(--accent); }
  /* Each preview takes its own theme's tokens from data-theme (app.css). */
  .preview {
    position: relative; display: flex; flex-direction: column; justify-content: flex-end; gap: 4px;
    height: 64px; padding: 8px; border-radius: 7px; overflow: hidden; border: 1px solid var(--border);
    background:
      radial-gradient(70px 44px at 10% 0%, var(--glow-a), transparent 75%),
      radial-gradient(60px 40px at 100% 0%, var(--glow-b), transparent 75%),
      var(--bg);
  }
  .preview::after {
    content: ''; position: absolute; inset: 0; background: var(--accent); opacity: calc(var(--motif-alpha) * 2);
    mask-image: var(--motif); mask-size: var(--motif-size); mask-repeat: repeat;
  }
  .dot { position: absolute; top: 8px; inset-inline-start: 8px; width: 12px; height: 12px; border-radius: 50%; background: var(--accent); }
  .line { height: 6px; border-radius: 3px; background: var(--accent); width: 70%; }
  .line.short { background: var(--surface-2); width: 45%; }
  .name { font-weight: 600; }
  .error { margin: 8px 4px 0; font-size: 13px; }
  @media (max-width: 720px) {
    .themes { margin-inline-end: 0; position: static; flex-shrink: 0; }
    .drawer { inset-inline: 16px; top: 64px; width: auto; }
    .grid { grid-template-columns: repeat(2, 1fr); }
  }
</style>
