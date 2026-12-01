<script>
  import Avatar from './Avatar.svelte';
  import LangMenu from './LangMenu.svelte';
  import ThemeMenu from './ThemeMenu.svelte';
  import { links, above } from '../lib/paths.js';
  import { router, navigate, backLink } from '../lib/router.svelte.js';
  import { session, shuffle, choose } from '../lib/profile.svelte.js';
  import { api } from '../lib/api.js';
  import { t } from '../lib/i18n.js';

  let q = $state(router.path === '/search' ? router.query.get('q') || '' : '');
  let timer;

  const nav = [
    { label: t('nav.home'), href: links.home(), on: () => router.path === '/' },
    { label: t('nav.browse'), href: links.browse(), on: () => router.path === '/browse' },
    { label: t('nav.series'), href: links.series(), on: () => router.path === '/series' },
    { label: t('nav.journeys'), href: links.journeys(), on: () => router.path.startsWith('/journey') },
    { label: t('nav.shelves'), href: links.shelves(), on: () => router.path.startsWith('/shel') },
    { label: t('nav.people'), href: links.people(), on: () => router.path === '/people' },
  ];

  // Results follow the typing; the search page replaces itself as it goes.
  function typed() {
    clearTimeout(timer);
    timer = setTimeout(() => {
      if (q.trim()) navigate(links.search(q.trim()), { replace: router.path === '/search' });
    }, 250);
  }
  // A new order for home's rows, shown at once: Home loads them again.
  async function reshuffle() {
    try {
      await shuffle();
    } catch {
      return; // the server is away for a moment: the order stays
    }
    if (router.path !== '/') navigate(links.home());
  }
  // Only what plays now: the profile's lists leave out titles a browser
  // cannot play yet (they wait for their encode); the page is drawn again.
  const playableOnly = $derived(session.profile.show === 'playable');
  async function togglePlayable() {
    try {
      const p = await api.put(`/api/profiles/${session.profile.id}/show`, { show: playableOnly ? '' : 'playable' });
      if (session.profile?.id === p.id) choose(p);
    } catch {
      // the server is away for a moment: nothing changes
    }
  }
  function submit(e) {
    e.preventDefault();
    clearTimeout(timer);
    if (q.trim()) navigate(links.search(q.trim()), { replace: router.path === '/search' });
  }
</script>

<header>
  {#if router.path !== '/'}
    <a class="back" href={above(router.path)} onclick={backLink} aria-label={t('watch.back')} title={t('watch.back')} data-back>
      <svg class="flip-rtl" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 5l-7 7 7 7"></path></svg>
      <span>{t('watch.back')}</span>
    </a>
  {/if}
  <a class="logo" href={links.home()}>openkino</a>
  <nav aria-label={t('nav.main')}>
    {#each nav as n}
      <a href={n.href} class:on={n.on()} aria-current={n.on() ? 'page' : undefined}>{n.label}</a>
    {/each}
  </nav>
  <div class="grow"></div>
  <a class="find" href={links.search('')} aria-label={t('search.label')}>
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="11" cy="11" r="7"></circle><path d="M20 20l-4-4"></path></svg>
  </a>
  <form role="search" onsubmit={submit}>
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="11" cy="11" r="7"></circle><path d="M20 20l-4-4"></path></svg>
    <input type="search" bind:value={q} oninput={typed} placeholder={t('search.placeholder')} aria-label={t('search.label')} />
  </form>
  <div class="tools">
    <button class="queue playable" class:on={playableOnly} onclick={togglePlayable} aria-pressed={playableOnly}
      aria-label={t('header.playable')} title={playableOnly ? t('header.playable-on') : t('header.playable')} data-playable-only={playableOnly || undefined}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle><path d="M10 8.5l5.5 3.5-5.5 3.5z" fill={playableOnly ? 'currentColor' : 'none'}></path></svg>
    </button>
    <button class="queue shuffle" onclick={reshuffle} aria-label={t('header.shuffle')} title={t('header.shuffle')}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M16 3h5v5M4 20L21 3M21 16v5h-5M15 15l6 6M4 4l5 5"></path></svg>
    </button>
    <LangMenu />
    <ThemeMenu />
    <a class="queue history" class:on={router.path === '/history'} href={links.history()} aria-label={t('nav.history')} title={t('nav.history')}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M12 7v5l3 2M3 12a9 9 0 1 0 3-6.7M3 4v4h4"></path></svg>
    </a>
    <a class="queue jobs" class:on={router.path === '/queue'} href={links.queue()} aria-label={t('queues.title')} title={t('queues.title')}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M4 6h11M4 12h11M4 18h7"></path><path d="M17 15l4 3-4 3z" fill="currentColor"></path></svg>
    </a>
    <a class="queue admin" class:on={router.path === '/admin'} href={links.admin()} aria-label={t('admin.title')} title={t('admin.title')}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><rect x="3" y="4" width="18" height="7" rx="2"></rect><rect x="3" y="13" width="18" height="7" rx="2"></rect><path d="M7 7.5h.01M7 16.5h.01"></path></svg>
    </a>
    <a class="me" href={links.profiles()} aria-label={t('header.profile', { name: session.profile.name })} title={session.profile.name}>
      <Avatar profile={session.profile} size={40} />
    </a>
  </div>
</header>

<style>
  header {
    display: flex; flex-wrap: wrap; align-items: center; gap: 16px 32px;
    padding: 14px var(--gutter); border-bottom: 1px solid var(--line);
  }
  /* Back, on every page but home: big, at the start, mirrored right to left. */
  .back {
    display: inline-flex; align-items: center; gap: 4px; min-height: 44px; padding: 0 14px 0 8px; margin-inline-end: -16px;
    border-radius: 999px; background: var(--surface); border: 1px solid var(--border); font-size: 15px; font-weight: 600;
  }
  .back:hover { color: var(--accent); border-color: var(--accent); }
  .logo { display: inline-flex; align-items: center; min-height: 44px; font-family: var(--display); font-size: 22px; font-weight: 700; color: var(--accent); }
  nav { display: flex; flex-wrap: wrap; gap: 4px 8px; font-size: 15px; font-weight: 500; }
  nav a { display: inline-flex; align-items: center; min-height: 44px; padding: 0 8px; }
  nav a.on { color: var(--accent); }
  .grow { flex: 1 1 40px; }
  /* The search box gives way first, so the bar stays on one line; when
     it still wraps (a large UI size), the icons move together and keep to
     the end of their line, where their drawers open towards the start. */
  form {
    display: flex; align-items: center; gap: 8px; height: 44px; flex: 0 1 280px; min-width: 150px; max-width: 100%;
    padding: 0 12px; border-radius: 8px; background: var(--surface); border: 1px solid var(--border); color: var(--muted);
  }
  .tools { display: flex; align-items: center; gap: 32px; margin-inline-start: auto; flex-shrink: 0; }
  input { flex: 1; min-width: 0; background: transparent; border: 0; outline: none; color: var(--text); font-size: 14px; }
  .queue {
    display: inline-flex; width: 44px; height: 44px; border-radius: 8px; align-items: center; justify-content: center;
    color: var(--muted); margin-inline-end: -24px;
  }
  button.queue { border: 0; background: transparent; cursor: pointer; padding: 0; }
  .queue:hover, .queue.on { color: var(--accent); background: var(--surface); }
  .playable.on { color: var(--on-accent); background: var(--accent); }
  .me { display: inline-flex; min-width: 44px; min-height: 44px; align-items: center; justify-content: center; }
  .find {
    display: none; width: 44px; height: 44px; border-radius: 8px; background: var(--surface);
    align-items: center; justify-content: center;
  }
  /* Phones: the tab bar has the sections; search gets its own page. */
  @media (max-width: 720px) {
    header { flex-wrap: nowrap; gap: 6px; padding-top: 12px; padding-bottom: 12px; }
    nav, form { display: none; }
    .queue { margin-inline-end: 0; }
    .grow { flex: 1 1 0; }
    .find { display: inline-flex; }
    .logo { font-size: 20px; }
    .back { margin-inline-end: 0; padding: 0; width: 44px; justify-content: center; flex-shrink: 0; }
    .back span { display: none; }
    .queue, .find, .me { flex-shrink: 0; }
    .tools { gap: 6px; }
  }
  /* Narrow phones: Back and seven icons fill the bar; the tab bar's Home is
     the way home, Home has its own shuffle button, and the queues and the
     admin page are for a bigger screen. */
  @media (max-width: 480px) {
    .logo, .shuffle, .admin, .jobs { display: none; }
    .tools { gap: 2px; }
  }
</style>
