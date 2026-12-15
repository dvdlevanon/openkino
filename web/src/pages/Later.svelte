<script>
  import TitleCard from '../components/TitleCard.svelte';
  import RemoveButton from '../components/RemoveButton.svelte';
  import Empty from '../components/Empty.svelte';
  import Grid from '../components/Grid.svelte';
  import { api } from '../lib/api.js';
  import { session } from '../lib/profile.svelte.js';
  import { setLater } from '../lib/later.svelte.js';
  import { meta } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import { kindName } from '../lib/words.js';

  // The profile's Watch later list, the latest added first. A title leaves
  // once watched; its ✕ takes it off now.
  let items = $state(null);
  let error = $state('');
  if (session.profile.keep_history) api.get('/api/later').then((l) => (items = l)).catch((e) => (error = e.message));

  async function remove(x) {
    const before = items;
    items = items.filter((y) => y.id !== x.id);
    try {
      await setLater(x.id, false);
    } catch (e) {
      items = before;
      error = e.message;
    }
  }
</script>

<div class="page">
  <h1>{t('nav.later')}</h1>
  {#if !session.profile.keep_history}
    <Empty icon="bookmark" title={t('later.none-kept', { name: session.profile.name })} hint={t('empty.own-profile')} />
  {:else if error}
    <p class="error" role="alert">{error}</p>
  {/if}
  {#if session.profile.keep_history && !items && !error}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {:else if items && !items.length}
    <Empty icon="bookmark" title={t('later.empty')} hint={t('later.empty-hint')} />
  {:else if items}
    <p class="muted count">{t('later.count', { n: items.length })}</p>
    <div class="results">
      <Grid min={176}>
        {#each items as x (x.id)}
          <div class="removable">
            <TitleCard title={x} sub={meta(x.year, kindName(x.kind))} bookmark={false} showProgress />
            <RemoveButton label={t('later.remove', { title: x.title })} onclick={() => remove(x)} data-remove={x.id} />
          </div>
        {/each}
      </Grid>
    </div>
  {/if}
</div>

<style>
  h1 { font-size: 28px; margin-bottom: 8px; }
  .count { margin: 0 0 24px; }
  .removable { position: relative; min-width: 0; }
</style>
