<script>
  import Header from './components/Header.svelte';
  import TabBar from './components/TabBar.svelte';
  import Busy from './components/Busy.svelte';
  import Keyboard from './components/Keyboard.svelte';
  import Profiles from './pages/Profiles.svelte';
  import Home from './pages/Home.svelte';
  import SimpleHome from './pages/SimpleHome.svelte';
  import Title from './pages/Title.svelte';
  import Person from './pages/Person.svelte';
  import Company from './pages/Company.svelte';
  import Browse from './pages/Browse.svelte';
  import Search from './pages/Search.svelte';
  import History from './pages/History.svelte';
  import Queue from './pages/Queue.svelte';
  import Admin from './pages/Admin.svelte';
  import People from './pages/People.svelte';
  import SeriesList from './pages/SeriesList.svelte';
  import Journeys from './pages/Journeys.svelte';
  import JourneyKind from './pages/JourneyKind.svelte';
  import Journey from './pages/Journey.svelte';
  import Shelves from './pages/Shelves.svelte';
  import Shelf from './pages/Shelf.svelte';
  import Watch from './pages/Watch.svelte';
  import Later from './pages/Later.svelte';
  import NotFound from './pages/NotFound.svelte';
  import { match } from './lib/paths.js';
  import { router, interceptLinks } from './lib/router.svelte.js';
  import { session, refresh, simple } from './lib/profile.svelte.js';
  import { langs, loadLangs, currentUI } from './lib/langs.svelte.js';
  import { setLocale } from './lib/i18n.js';
  import { themeOf, zoomOf } from './lib/themes.js';
  import { tabTitle } from './lib/pagetitle.svelte.js';

  const routes = [
    ['/', Home],
    ['/title/:id', Title],
    ['/person/:id', Person],
    ['/company/:id', Company],
    ['/browse', Browse],
    ['/search', Search],
    ['/history', History],
    ['/later', Later],
    ['/queue', Queue],
    ['/admin', Admin],
    ['/people', People],
    ['/series', SeriesList],
    ['/journeys', Journeys],
    ['/journeys/:kind', JourneyKind],
    ['/journeys/:kind/:group', JourneyKind],
    ['/journey/:id', Journey],
    ['/shelves', Shelves],
    ['/shelf/:id', Shelf],
    ['/watch/:videoId', Watch],
  ];

  const page = $derived.by(() => {
    for (const [pattern, component] of routes) {
      const params = match(pattern, router.path);
      if (params) return { component: component === Home && simple() ? SimpleHome : component, params };
    }
    return { component: NotFound, params: {} };
  });
  const bare = $derived(router.path.startsWith('/watch/'));

  refresh();
  loadLangs();

  // The interface's language: the profile's, else the config's default.
  // Everything below is keyed on it, so it is drawn again when it changes.
  const ui = $derived(setLocale(currentUI()));

  // The tab's title follows the page (and the interface's language); the
  // profiles screen is its own page whatever the address.
  $effect(() => {
    ui;
    document.title = tabTitle(!session.profile ? '/profiles' : router.path);
  });

  // The profile's colour theme and size, on the root so the whole page
  // takes them.
  $effect(() => {
    document.documentElement.dataset.theme = themeOf(session.profile);
    const z = zoomOf(session.profile);
    document.documentElement.dataset.zoom = z;
    document.documentElement.style.setProperty('--z', z / 100);
  });
</script>

<svelte:document onclick={interceptLinks} />

<Busy />
{#if langs.ready}{#key ui}
  {#if !session.profile || router.path === '/profiles'}
    <Profiles />
  {:else}
    <Header tabs={!bare && !simple()} />
    <main id="main" class:bare class:tabbed={!bare && !simple()}>
      <!-- A new page on each address, except Browse, which follows its own
           query so its pickers keep their place; and when the profile's
           language, what its lists show or its mode changes. -->
      {#key router.path + (router.path === '/browse' ? '' : router.search) + (session.profile.metadata_lang ?? '') + (session.profile.show ?? '') + (session.profile.mode ?? '')}
        <page.component {...page.params} />
      {/key}
    </main>
    {#if !bare && !simple()}<TabBar />{/if}
  {/if}
  <Keyboard />
{/key}{/if}

<style>
  @media (max-width: 720px) {
    main.tabbed { padding-bottom: calc(72px + env(safe-area-inset-bottom)); }
  }
</style>
