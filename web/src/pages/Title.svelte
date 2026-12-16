<script>
  import { nameThisPage } from '../lib/pagetitle.svelte.js';
  import Movie from './Movie.svelte';
  import SimpleTitle from './SimpleTitle.svelte';
  import Series from './Series.svelte';
  import { api } from '../lib/api.js';
  import { simple } from '../lib/profile.svelte.js';
  import { t } from '../lib/i18n.js';

  let { id } = $props();
  let title = $state(null);
  let error = $state('');

  async function load() {
    try {
      title = await api.get('/api/titles/' + encodeURIComponent(id));
      nameThisPage(title.title);
    } catch (e) {
      error = e.status === 404 ? t('title.not-found') : e.message;
    }
  }
  load();
</script>

{#if title}
  {#if simple()}<SimpleTitle {title} reload={load} />{:else if title.kind === 'series'}<Series {title} reload={load} />{:else}<Movie {title} reload={load} />{/if}
{:else if error}
  <div class="page"><h1>{t('not-found')}</h1><p class="muted" role="alert">{error}</p></div>
{:else}
  <div class="page"><p class="muted" aria-busy="true">{t('loading')}</p></div>
{/if}
