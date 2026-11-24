<script>
  import { links } from '../lib/paths.js';
  import { router } from '../lib/router.svelte.js';
  import { t } from '../lib/i18n.js';
  // The phone's bottom tab bar.
  const kind = $derived(router.path === '/browse' ? router.query.get('kind') || '' : null);
  const tabs = $derived([
    { label: t('nav.home'), href: links.home(), on: router.path === '/', icon: 'M3 11l9-7 9 7v9h-6v-6H9v6H3z' },
    { label: t('nav.movies'), href: links.browse({ kind: 'movie' }), on: kind === 'movie', icon: 'M3 5h18v14H3zM7 5v14M17 5v14' },
    { label: t('nav.series'), href: links.browse({ kind: 'series' }), on: kind === 'series', icon: 'M3 6h18v13H3zM8 3l4 3 4-3' },
    { label: t('nav.browse'), href: links.browse(), on: kind === '', icon: 'M4 6h16M4 12h16M4 18h10' },
    { label: t('nav.history'), href: links.history(), on: router.path === '/history', icon: 'M12 7v5l3 2M3 12a9 9 0 1 0 3-6.7M3 4v4h4' },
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
    grid-template-columns: repeat(5, minmax(0, 1fr)); padding: 4px 0 calc(8px + env(safe-area-inset-bottom));
    background: var(--bg); border-top: 1px solid var(--line);
  }
  a { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 3px; min-height: 52px; font-size: 12px; color: var(--muted); }
  a.on { color: var(--accent); }
  @media (max-width: 720px) {
    .tabbar { display: grid; }
  }
</style>
