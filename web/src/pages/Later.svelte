<script>
  import TitleCard from '../components/TitleCard.svelte';
  import RemoveButton from '../components/RemoveButton.svelte';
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
    <p class="muted">{t('later.none-kept', { name: session.profile.name })}</p>
  {:else if error}
    <p class="error" role="alert">{error}</p>
  {/if}
  {#if session.profile.keep_history && !items && !error}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {:else if items && !items.length}
    <div class="empty">
      <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" aria-hidden="true"><path d="M6 3h12v18l-6-4.5L6 21z"></path></svg>
      <p>{t('later.empty')}</p>
      <p class="muted">{t('later.empty-hint')}</p>
    </div>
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
  .empty {
    display: flex; flex-direction: column; align-items: center; gap: 4px; text-align: center;
    margin-top: 48px; padding: 40px 24px; border: 1px dashed var(--border); border-radius: 20px; color: var(--muted);
  }
  .empty p { margin: 0; }
  .empty p:first-of-type { margin-top: 8px; color: var(--text); font-size: 18px; font-weight: 600; }
</style>
