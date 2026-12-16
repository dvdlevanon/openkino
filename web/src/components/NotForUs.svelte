<script>
  import { untrack } from 'svelte';
  import { api } from '../lib/api.js';
  import { t } from '../lib/i18n.js';
  // Keeps a title out of simple mode's programme, for the whole house, or
  // lets it back in. undo: show only the way back, for a title kept out.
  let { id, value = false, undo = false } = $props();
  let out = $state(untrack(() => !!value));
  let error = $state('');
  async function set(to) {
    error = '';
    try {
      const path = '/api/not-for-us/' + encodeURIComponent(id);
      if (to) await api.put(path);
      else await api.del(path);
      out = to;
    } catch (e) {
      error = e.message;
    }
  }
</script>

{#if out}
  {#if !undo}<span class="muted" role="status">{t('notforus.done')}</span>{/if}
  <button class="btn" onclick={() => set(false)} data-not-for-us="out">{t('notforus.undo')}</button>
{:else if !undo}
  <button class="btn ghost" onclick={() => set(true)} title={t('notforus.hint')} data-not-for-us="in">{t('notforus.button')}</button>
{/if}
{#if error}<span class="error" role="alert">{error}</span>{/if}
