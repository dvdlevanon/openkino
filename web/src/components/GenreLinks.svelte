<script>
  import { genreIds } from '../lib/catalog.js';
  import { links } from '../lib/paths.js';
  import { genreName } from '../lib/words.js';
  let { genres = [] } = $props();
  let ids = $state(new Map());
  genreIds().then((m) => (ids = m)).catch(() => {});
</script>

{#each genres as g}
  {#if ids.has(g)}<a class="g" href={links.browse({ genre: ids.get(g) })}>{genreName(g)}</a>{:else}<span>{genreName(g)}</span>{/if}
{/each}

<style>
  .g { text-decoration: underline; text-underline-offset: 3px; }
</style>
