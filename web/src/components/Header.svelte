<script>
  import Avatar from './Avatar.svelte';
  import LangMenu from './LangMenu.svelte';
  import ThemeMenu from './ThemeMenu.svelte';
  import CopyStatus from './CopyStatus.svelte';
  import Logo from './Logo.svelte';
  import { links, above } from '../lib/paths.js';
  import { sections } from '../lib/sections.js';
  import { router, navigate, backLink } from '../lib/router.svelte.js';
  import { session, shuffle, choose, simple, setMode } from '../lib/profile.svelte.js';
  import { api } from '../lib/api.js';
  import { t } from '../lib/i18n.js';
  import { typing } from '../lib/osk.svelte.js';

  // tabs: the section tabs under the bar (not on the player).
  let { tabs = true } = $props();

  // The bar's height, as --top-bar on the root: the player starts below it
  // and sticky things on pages stop under it.
  let bar = $state();
  $effect(() => {
    const root = document.documentElement.style;
    const ro = new ResizeObserver(() => root.setProperty('--top-bar', bar.offsetHeight + 'px'));
    ro.observe(bar);
    return () => {
      ro.disconnect();
      root.removeProperty('--top-bar');
    };
  });

  let q = $state(router.path === '/search' ? router.query.get('q') || '' : '');
  let timer;

  const nav = sections.map((n) => ({ label: t(n.key), href: n.href(), on: () => n.on(router.path), icon: n.icon }));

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
  // Simple mode and back. A title or the player stays; any other page may
  // not be in the new mode's bar, so home.
  async function switchMode() {
    try {
      await setMode(simple() ? 'advanced' : '');
    } catch {
      return; // the server is away for a moment: nothing changes
    }
    if (!/^\/(title|watch)\//.test(router.path) && router.path !== '/') navigate(links.home());
  }
  function submit(e) {
    e.preventDefault();
    clearTimeout(timer);
    if (q.trim()) navigate(links.search(q.trim()), { replace: router.path === '/search' });
  }
</script>

<header bind:this={bar} class:simple={simple()}>
  <div class="top">
    {#if router.path !== '/'}
      <a class="back" href={above(router.path)} onclick={backLink} aria-label={t('watch.back')} title={t('watch.back')} data-back>
        <svg class="flip-rtl" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 5l-7 7 7 7"></path></svg>
        <span>{t('watch.back')}</span>
      </a>
    {/if}
    <a class="logo" href={links.home()} aria-label="openkino">
      <Logo size={34} />
      <span class="word" dir="ltr"><span class="open">open</span>kino</span>
    </a>
    <div class="grow"></div>
    <a class="find" href={links.search('')} aria-label={t('search.label')}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="11" cy="11" r="7"></circle><path d="M20 20l-4-4"></path></svg>
    </a>
    <form role="search" onsubmit={submit}>
      <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="11" cy="11" r="7"></circle><path d="M20 20l-4-4"></path></svg>
      <input type="search" use:typing bind:value={q} oninput={typed} placeholder={t('search.placeholder')} aria-label={t('search.label')} />
    </form>
    <div class="tools">
      {#if simple()}
      <LangMenu />
      <ThemeMenu />
      <button class="mode" class:inner={router.path !== '/'} onclick={switchMode} aria-label={t('mode.to-advanced')} title={t('mode.to-advanced-hint')} data-mode="simple">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><path d="M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z"></path></svg>
        <span>{t('mode.to-advanced')}</span>
      </button>
      {:else}
      <button class="queue tosimple" class:inner={router.path !== '/'} onclick={switchMode} aria-label={t('mode.to-simple')} title={t('mode.to-simple')} data-mode="advanced">
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 11V8a3 3 0 0 1 3-3h8a3 3 0 0 1 3 3v3M3 13a2 2 0 0 1 4 0v2h10v-2a2 2 0 0 1 4 0v5H3zM6 18v2M18 18v2"></path></svg>
      </button>
      <button class="queue playable" class:on={playableOnly} onclick={togglePlayable} aria-pressed={playableOnly}
        aria-label={t('header.playable')} title={playableOnly ? t('header.playable-on') : t('header.playable')} data-playable-only={playableOnly || undefined}>
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle><path d="M10 8.5l5.5 3.5-5.5 3.5z" fill={playableOnly ? 'currentColor' : 'none'}></path></svg>
      </button>
      <button class="queue shuffle" onclick={reshuffle} aria-label={t('header.shuffle')} title={t('header.shuffle')}>
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M16 3h5v5M4 20L21 3M21 16v5h-5M15 15l6 6M4 4l5 5"></path></svg>
      </button>
      <span class="sep" aria-hidden="true"></span>
      <CopyStatus />
      <LangMenu />
      <ThemeMenu />
      <span class="sep" aria-hidden="true"></span>
      <a class="queue history" class:on={router.path === '/history'} href={links.history()} aria-label={t('nav.history')} title={t('nav.history')}>
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M12 7v5l3 2M3 12a9 9 0 1 0 3-6.7M3 4v4h4"></path></svg>
      </a>
      <a class="queue jobs" class:on={router.path === '/queue'} href={links.queue()} aria-label={t('queues.title')} title={t('queues.title')}>
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M4 6h11M4 12h11M4 18h7"></path><path d="M17 15l4 3-4 3z" fill="currentColor"></path></svg>
      </a>
      <a class="queue admin" class:on={router.path === '/admin'} href={links.admin()} aria-label={t('admin.title')} title={t('admin.title')}>
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><rect x="3" y="4" width="18" height="7" rx="2"></rect><rect x="3" y="13" width="18" height="7" rx="2"></rect><path d="M7 7.5h.01M7 16.5h.01"></path></svg>
      </a>
      {/if}
      <a class="me" href={links.profiles()} aria-label={t('header.profile', { name: session.profile.name })} title={session.profile.name}>
        <Avatar profile={session.profile} size={40} />
      </a>
    </div>
  </div>
</header>
{#if tabs}
  <nav class="sections" aria-label={t('nav.main')}>
    {#each nav as n}
      <a href={n.href} class:on={n.on()} aria-current={n.on() ? 'page' : undefined}
        ><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={n.icon}></path></svg>{n.label}</a>
    {/each}
  </nav>
{/if}

<style>
  /* The top bar: the brand, search, the tools and the profile, always on
     screen: stuck to the top while the page scrolls, and above the player.
     Its height is --top-bar on the root (see the script). Below it on a
     computer, the sections as big tabs, part of the page (they scroll away;
     not on the player). A phone has no tabs here: they are in the bottom
     tab bar. */
  header {
    position: sticky; top: 0; z-index: 30; border-bottom: 1px solid var(--line);
    background: color-mix(in srgb, var(--bg) 88%, transparent); backdrop-filter: blur(12px);
  }
  .top { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 20px; padding: 12px var(--gutter); }
  /* Back, on every page but home: big, at the start, mirrored right to left. */
  .back {
    display: inline-flex; align-items: center; gap: 4px; min-height: 44px; padding: 0 16px 0 10px;
    border-radius: 999px; background: var(--surface); border: 1px solid var(--border); font-size: 15px; font-weight: 600;
    transition: color var(--dur) var(--ease), border-color var(--dur) var(--ease), background var(--dur) var(--ease), transform var(--dur-fast) var(--ease);
  }
  .back:hover { color: var(--accent); border-color: var(--accent); background: var(--surface-2); }
  .back:active { transform: scale(0.95); }
  .logo {
    display: inline-flex; align-items: center; gap: 12px; min-height: 44px; color: var(--accent);
    font-family: var(--display); font-size: 25px; font-weight: 800; letter-spacing: -0.02em;
    transition: transform var(--dur) var(--ease);
  }
  .logo:hover { color: var(--accent); }
  .logo:hover :global(.mark) { transform: rotate(-6deg) scale(1.06); }
  .logo :global(.mark) { transition: transform var(--dur) var(--ease); }
  .logo:active { transform: scale(0.97); }
  .open { color: var(--text); font-weight: 600; }
  .grow { flex: 1 1 0; }
  /* The search box gives way first, so the row stays one line; when it
     still wraps (a large UI size), the tools move together and keep to the
     end of their line, where their drawers open towards the start. */
  form {
    display: flex; align-items: center; gap: 10px; height: 46px; flex: 3 1 150px; min-width: 150px; max-width: 340px;
    padding: 0 16px; border-radius: 999px; background: var(--surface); border: 1px solid var(--border); color: var(--muted);
    transition: border-color var(--dur) var(--ease), box-shadow var(--dur) var(--ease), max-width var(--dur) var(--ease), background var(--dur) var(--ease);
  }
  form:hover { background: var(--surface-2); }
  form:focus-within { max-width: 420px; border-color: var(--accent); box-shadow: 0 0 0 4px var(--accent-soft); color: var(--accent); }
  input { flex: 1; min-width: 0; background: transparent; border: 0; outline: none; color: var(--text); font-size: 15px; }
  .tools { display: flex; align-items: center; gap: 4px; margin-inline-start: auto; flex-shrink: 0; }
  .sep { width: 1px; height: 26px; margin: 0 8px; background: var(--border); }
  .queue {
    display: inline-flex; width: 46px; height: 46px; border-radius: 14px; align-items: center; justify-content: center;
    color: var(--muted); transition: color var(--dur) var(--ease), background var(--dur) var(--ease), transform var(--dur-fast) var(--ease);
  }
  button.queue { border: 0; background: transparent; cursor: pointer; padding: 0; }
  .queue:hover { color: var(--text); background: var(--surface-2); }
  .queue:active { transform: scale(0.9); }
  .queue.on { color: var(--accent); background: var(--accent-soft); }
  .playable.on { color: var(--on-accent); background: var(--accent); }
  .playable.on:hover { filter: brightness(1.08); }
  .mode {
    display: inline-flex; align-items: center; justify-content: center; margin-inline-start: 8px; min-height: 44px; padding: 0 18px; border-radius: 999px; border: 1px solid var(--border); background: transparent;
    color: var(--muted); font-size: 14px; font-weight: 600; white-space: nowrap; cursor: pointer;
    transition: color var(--dur) var(--ease), border-color var(--dur) var(--ease);
  }
  .mode svg { display: none; }
  .mode:hover { color: var(--accent); border-color: var(--accent); }
  .me {
    display: inline-flex; min-width: 46px; min-height: 46px; align-items: center; justify-content: center; margin-inline-start: 10px;
    border-radius: 50%; transition: transform var(--dur) var(--ease), box-shadow var(--dur) var(--ease);
  }
  .me:hover { transform: scale(1.06); box-shadow: 0 0 0 3px var(--bg), 0 0 0 5px var(--accent); }
  .me:active { transform: scale(0.96); }
  nav { display: flex; flex-wrap: wrap; gap: 6px; padding: 14px var(--gutter); border-bottom: 1px solid var(--line); }
  nav a {
    display: inline-flex; align-items: center; gap: 10px; min-height: 48px; padding: 0 20px 0 16px; border-radius: 999px;
    font-size: 16px; font-weight: 600; color: var(--soft); border: 1px solid transparent;
    transition: color var(--dur) var(--ease), background var(--dur) var(--ease), border-color var(--dur) var(--ease), transform var(--dur-fast) var(--ease);
  }
  nav a svg { opacity: 0.75; transition: opacity var(--dur) var(--ease), transform var(--dur) var(--ease); }
  nav a:hover { color: var(--text); background: var(--surface-2); }
  nav a:hover svg { opacity: 1; transform: translateY(-1px); }
  nav a:active { transform: scale(0.95); }
  nav a.on { color: var(--accent); background: var(--accent-soft); border-color: color-mix(in srgb, var(--accent) 30%, transparent); }
  nav a.on svg { opacity: 1; }
  .find {
    display: none; width: 44px; height: 44px; border-radius: 12px; background: var(--surface);
    align-items: center; justify-content: center;
  }
  /* Phones: the tab bar has the sections; search gets its own page. */
  @media (max-width: 720px) {
    .top { flex-wrap: nowrap; gap: 6px; padding-top: 12px; padding-bottom: 12px; }
    nav, form, .sep { display: none; }
    .grow { flex: 1 1 0; }
    .find { display: inline-flex; }
    .logo { font-size: 21px; gap: 8px; }
    .logo :global(.mark) { width: 28px; height: 28px; }
    .back { padding: 0; width: 44px; justify-content: center; flex-shrink: 0; }
    .back span { display: none; }
    .queue { width: 44px; height: 44px; }
    .queue, .find, .me { flex-shrink: 0; }
    .me { margin-inline-start: 0; }
    .tools { gap: 6px; }
  }
  /* Narrow phones: Back and seven icons fill the bar; the tab bar's Home is
     the way home (and has the way to simple mode), Home has its own shuffle button, and the queues and the
     admin page are for a bigger screen. */
  @media (max-width: 480px) {
    .logo, .shuffle, .admin, .jobs, .tosimple.inner, .mode.inner { display: none; }
    .mode { width: 44px; margin: 0; padding: 0; }
    .mode svg { display: block; }
    .mode span { display: none; }
    /* Simple mode has no tab bar: the mark is the way home. */
    .simple .logo { display: inline-flex; min-width: 44px; justify-content: center; }
    .simple .word { display: none; }
    .tools { gap: 2px; }
    /* A copy to a drive shows only while it goes (or failed), in History's place. */
    .tools :global(.copystatus:not(.live)) { display: none; }
    .tools:has(:global(.copystatus.live)) .history { display: none; }
  }
</style>
