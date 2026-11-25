<script>
  // The top bar's theme drawer: a card per theme, each a small preview of
  // its background and accent; a pick applies at once and is saved in the
  // active profile.
  import { api } from '../lib/api.js';
  import { session, choose } from '../lib/profile.svelte.js';
  import { themes, themeOf } from '../lib/themes.js';
  import { t } from '../lib/i18n.js';

  let open = $state(false);
  let box = $state();
  let error = $state('');
  const current = $derived(themeOf(session.profile));

  async function pick(id) {
    error = '';
    try {
      const p = await api.put(`/api/profiles/${session.profile.id}/theme`, { theme: id });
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
    title={t('themes.label')} aria-label={t('themes.label')}>
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
      <path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.7-.8 1.7-1.7 0-.5-.2-.9-.5-1.2-.3-.3-.5-.7-.5-1.2 0-.9.8-1.7 1.7-1.7H16a5 5 0 0 0 5-5c0-4-4-7.2-9-7.2z"></path>
      <circle cx="7.5" cy="11" r="1.2" fill="currentColor"></circle><circle cx="10.5" cy="7" r="1.2" fill="currentColor"></circle>
      <circle cx="15.5" cy="7.5" r="1.2" fill="currentColor"></circle>
    </svg>
  </button>
  {#if open}
    <div class="drawer" role="menu" aria-label={t('themes.label')}>
      <p class="head">{t('themes.label')}</p>
      <div class="grid">
        {#each themes as th}
          <button role="menuitemradio" aria-checked={current === th.id} class="card" data-theme-pick={th.id} onclick={() => pick(th.id)}>
            <span class="preview" data-theme={th.id}>
              <span class="dot"></span><span class="line"></span><span class="line short"></span>
            </span>
            <span class="name">{t('themes.' + th.id)}</span>
          </button>
        {/each}
      </div>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
    </div>
  {/if}
</div>

<style>
  .themes { position: relative; margin-inline-end: -24px; }
  .toggle {
    display: inline-flex; width: 44px; height: 44px; border-radius: 8px; align-items: center; justify-content: center;
    border: 0; background: transparent; color: var(--muted);
  }
  .toggle:hover, .toggle.on { color: var(--accent); background: var(--surface); }
  .drawer {
    position: absolute; top: calc(100% + 6px); inset-inline-end: 0; z-index: 20; width: min(440px, calc(100vw - 32px));
    padding: 12px; background: var(--surface); border: 1px solid var(--border); border-radius: 12px;
    box-shadow: 0 8px 32px rgba(0, 0, 0, 0.5);
  }
  .head { margin: 2px 4px 10px; font-size: 12px; font-weight: 600; color: var(--muted); }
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
