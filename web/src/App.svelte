<script>
  import Header from './components/Header.svelte';
  import TabBar from './components/TabBar.svelte';
  import Profiles from './pages/Profiles.svelte';
  import Home from './pages/Home.svelte';
  import Title from './pages/Title.svelte';
  import Person from './pages/Person.svelte';
  import Company from './pages/Company.svelte';
  import Browse from './pages/Browse.svelte';
  import Search from './pages/Search.svelte';
  import History from './pages/History.svelte';
  import Queue from './pages/Queue.svelte';
  import Watch from './pages/Watch.svelte';
  import NotFound from './pages/NotFound.svelte';
  import { match, links } from './lib/paths.js';
  import { router, interceptLinks } from './lib/router.svelte.js';
  import { session, refresh } from './lib/profile.svelte.js';

  const routes = [
    ['/', Home],
    ['/title/:id', Title],
    ['/person/:id', Person],
    ['/company/:id', Company],
    ['/browse', Browse],
    ['/search', Search],
    ['/history', History],
    ['/queue', Queue],
    ['/watch/:videoId', Watch],
  ];

  const page = $derived.by(() => {
    for (const [pattern, component] of routes) {
      const params = match(pattern, router.path);
      if (params) return { component, params };
    }
    return { component: NotFound, params: {} };
  });
  const bare = $derived(router.path.startsWith('/watch/'));

  refresh();
</script>

<svelte:document onclick={interceptLinks} />

{#if !session.profile || router.path === '/profiles'}
  <Profiles />
{:else}
  {#if !bare}<Header />{/if}
  <main id="main" class:bare>
    {#key router.path + router.search}
      <page.component {...page.params} />
    {/key}
    {#if !bare}
      <footer><a href={links.queue()}>Encode queue</a></footer>
    {/if}
  </main>
  {#if !bare}<TabBar />{/if}
{/if}

<style>
  footer { padding: 40px var(--gutter) 24px; font-size: 13px; }
  footer a { color: var(--muted); display: inline-flex; align-items: center; min-height: 44px; }
  footer a:hover { color: var(--text); }
  @media (max-width: 720px) {
    main:not(.bare) { padding-bottom: calc(72px + env(safe-area-inset-bottom)); }
  }
</style>
