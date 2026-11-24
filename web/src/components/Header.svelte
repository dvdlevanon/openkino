<script>
  import Avatar from './Avatar.svelte';
  import { links } from '../lib/paths.js';
  import { router, navigate } from '../lib/router.svelte.js';
  import { session } from '../lib/profile.svelte.js';
  import { langs, loadLangs, current, setLang, setUILang } from '../lib/langs.svelte.js';
  import { t } from '../lib/i18n.js';
  import { langLabel } from '../lib/format.js';
  import { languageName } from '../lib/catalog.js';

  loadLangs();
  const lang = $derived(current());
  const next = $derived(langs.metadata.length > 1 ? langs.metadata[(langs.metadata.indexOf(lang) + 1) % langs.metadata.length] : '');
  // One switch for both: titles and descriptions, and the interface when
  // it comes in that language (profile settings set them apart).
  async function switchLang() {
    try {
      const to = next;
      if (langs.ui.includes(to)) await setUILang(session.profile.id, to);
      await setLang(session.profile.id, to);
    } catch {
      // the server is away: the choice stays as it was
    }
  }

  let q = $state(router.path === '/search' ? router.query.get('q') || '' : '');
  let timer;

  const nav = [
    { label: t('nav.home'), href: links.home(), on: () => router.path === '/' },
    { label: t('nav.movies'), href: links.browse({ kind: 'movie' }), on: () => router.path === '/browse' && router.query.get('kind') === 'movie' },
    { label: t('nav.series'), href: links.browse({ kind: 'series' }), on: () => router.path === '/browse' && router.query.get('kind') === 'series' },
    { label: t('nav.browse'), href: links.browse(), on: () => router.path === '/browse' && !router.query.get('kind') },
    { label: t('nav.history'), href: links.history(), on: () => router.path === '/history' },
  ];

  // Results follow the typing; the search page replaces itself as it goes.
  function typed() {
    clearTimeout(timer);
    timer = setTimeout(() => {
      if (q.trim()) navigate(links.search(q.trim()), { replace: router.path === '/search' });
    }, 250);
  }
  function submit(e) {
    e.preventDefault();
    clearTimeout(timer);
    if (q.trim()) navigate(links.search(q.trim()), { replace: router.path === '/search' });
  }
</script>

<header>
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
  {#if next}
    <button class="lang" onclick={switchLang} title={t('header.lang', { now: languageName(lang), next: languageName(next) })}
      aria-label={t('header.lang', { now: languageName(lang), next: languageName(next) })}>{langLabel(lang)}</button>
  {/if}
  <a class="queue" class:on={router.path === '/queue'} href={links.queue()} aria-label={t('queue.title')} title={t('queue.title')}>
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M4 6h11M4 12h11M4 18h7"></path><path d="M17 15l4 3-4 3z" fill="currentColor"></path></svg>
  </a>
  <a class="me" href={links.profiles()} aria-label={t('header.profile', { name: session.profile.name })} title={session.profile.name}>
    <Avatar profile={session.profile} size={40} />
  </a>
</header>

<style>
  header {
    display: flex; flex-wrap: wrap; align-items: center; gap: 16px 32px;
    padding: 14px var(--gutter); border-bottom: 1px solid var(--line);
  }
  .logo { display: inline-flex; align-items: center; min-height: 44px; font-family: var(--display); font-size: 22px; font-weight: 700; color: var(--accent); }
  nav { display: flex; flex-wrap: wrap; gap: 4px 8px; font-size: 15px; font-weight: 500; }
  nav a { display: inline-flex; align-items: center; min-height: 44px; padding: 0 8px; }
  nav a.on { color: var(--accent); }
  .grow { flex: 1 1 40px; }
  form {
    display: flex; align-items: center; gap: 8px; height: 44px; width: 280px; max-width: 100%;
    padding: 0 12px; border-radius: 8px; background: var(--surface); border: 1px solid var(--border); color: var(--muted);
  }
  input { flex: 1; min-width: 0; background: transparent; border: 0; outline: none; color: var(--text); font-size: 14px; }
  .lang {
    width: 44px; height: 44px; border-radius: 8px; border: 1px solid var(--border); background: var(--surface);
    color: var(--muted); font-size: 14px; font-weight: 600; cursor: pointer; margin-inline-end: -24px;
  }
  .lang:hover { color: var(--text); }
  .queue {
    display: inline-flex; width: 44px; height: 44px; border-radius: 8px; align-items: center; justify-content: center;
    color: var(--muted); margin-inline-end: -24px;
  }
  .queue:hover, .queue.on { color: var(--accent); background: var(--surface); }
  .me { display: inline-flex; min-width: 44px; min-height: 44px; align-items: center; justify-content: center; }
  .find {
    display: none; width: 44px; height: 44px; border-radius: 8px; background: var(--surface);
    align-items: center; justify-content: center;
  }
  /* Phones: the tab bar has the sections; search gets its own page. */
  @media (max-width: 720px) {
    header { flex-wrap: nowrap; gap: 12px; padding-top: 12px; padding-bottom: 12px; }
    nav, form { display: none; }
    .find { display: inline-flex; }
    .logo { font-size: 20px; }
  }
</style>
