<script>
  import { router } from '../lib/router.svelte.js';
  import { sections } from '../lib/sections.js';
  import { t } from '../lib/i18n.js';
  // The phone's bottom tab bar.
  const tabs = $derived(sections.map((s) => ({ label: t(s.short || s.key), href: s.href(), on: s.on(router.path), icon: s.icon })));
</script>

<nav class="tabbar" aria-label={t('nav.sections')}>
  {#each tabs as tab}
    <a href={tab.href} class:on={tab.on} aria-current={tab.on ? 'page' : undefined}>
      <span class="icon"><svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={tab.icon}></path></svg></span>
      {tab.label}
    </a>
  {/each}
</nav>

<style>
  .tabbar {
    display: none; position: fixed; inset-inline: 0; bottom: 0; z-index: 10;
    grid-template-columns: repeat(7, minmax(0, 1fr)); padding: 6px 4px calc(8px + env(safe-area-inset-bottom));
    background: color-mix(in srgb, var(--bg) 88%, transparent); backdrop-filter: blur(14px);
    border-top: 1px solid var(--line);
  }
  a {
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 2px; min-height: 52px;
    font-size: 11px; font-weight: 600; color: var(--muted); transition: color var(--dur) var(--ease);
  }
  .icon {
    display: inline-flex; align-items: center; justify-content: center; width: 48px; height: 28px; border-radius: 999px;
    transition: background var(--dur) var(--ease), transform var(--dur-fast) var(--ease);
  }
  a:active .icon { transform: scale(0.9); }
  a.on { color: var(--accent); }
  a.on .icon { background: var(--accent-soft); }
  @media (max-width: 720px) {
    .tabbar { display: grid; }
  }
</style>
