<script>
  import { links } from '../lib/paths.js';
  import { router } from '../lib/router.svelte.js';
  import { t } from '../lib/i18n.js';
  // The phone's bottom tab bar.
  const tabs = $derived([
    { label: t('nav.home'), href: links.home(), on: router.path === '/', icon: 'M3 11l9-7 9 7v9h-6v-6H9v6H3z' },
    { label: t('nav.browse'), href: links.browse(), on: router.path === '/browse', icon: 'M4 6h16M4 12h16M4 18h10' },
    { label: t('nav.series'), href: links.series(), on: router.path === '/series', icon: 'M3 7h18v12H3zM8 3l4 4 4-4' },
    { label: t('nav.journeys'), href: links.journeys(), on: router.path.startsWith('/journey'), icon: 'M3 18c3 0 4-3 6-6s3-6 6-6h6M17 2l4 4-4 4M3 6h3M9 18h12' },
    { label: t('nav.shelves'), href: links.shelves(), on: router.path.startsWith('/shel'), icon: 'M3 4h18M3 12h18M3 20h18M6 4v8M10 4v8M15 12v8M19 12v8' },
    { label: t('nav.people'), href: links.people(), on: router.path === '/people', icon: 'M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM2 21v-1a7 7 0 0 1 14 0v1M16 3.5a4 4 0 0 1 0 7M18 14a6 6 0 0 1 4 6v1' },
  ]);
</script>

<nav class="tabbar" aria-label={t('nav.sections')}>
  {#each tabs as tab}
    <a href={tab.href} class:on={tab.on} aria-current={tab.on ? 'page' : undefined}>
      <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d={tab.icon}></path></svg>
      {tab.label}
    </a>
  {/each}
</nav>

<style>
  .tabbar {
    display: none; position: fixed; inset-inline: 0; bottom: 0; z-index: 10;
    grid-template-columns: repeat(6, minmax(0, 1fr)); padding: 4px 0 calc(8px + env(safe-area-inset-bottom));
    background: var(--bg); border-top: 1px solid var(--line);
  }
  a { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 3px; min-height: 52px; font-size: 12px; color: var(--muted); }
  a.on { color: var(--accent); }
  @media (max-width: 720px) {
    .tabbar { display: grid; }
  }
</style>
