<script>
  // Loading shows a promise's state: children(data) when it resolves.
  import { t } from '../lib/i18n.js';
  let { promise, children } = $props();
</script>

{#await promise}
  <p class="muted wait" aria-busy="true">{t('loading')}</p>
{:then data}
  {@render children(data)}
{:catch err}
  <p class="error" role="alert">{err.message}</p>
{/await}

<style>
  .wait { min-height: 40vh; }
</style>
