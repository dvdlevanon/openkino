<script>
  // Shows that a title's video waits for its AV1 encode, with a button to
  // put it first in the encode queue.
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { toFront } from '../lib/queue.js';

  let { titleId } = $props();
  let queue = $state(null);
  let error = $state('');
  api.get('/api/encode-queue').then((q) => (queue = q)).catch(() => {}); // only a hint: quiet when it fails

  const mine = $derived(queue ? queue.items.filter((it) => it.title_id === titleId) : []);
  const first = $derived(queue && mine.length > 0 && queue.items.slice(0, mine.length).every((it) => it.title_id === titleId));

  async function next() {
    error = '';
    try {
      const ids = toFront(queue.items.map((it) => it.video_id), (id) => mine.some((it) => it.video_id === id));
      queue = await api.put('/api/encode-queue', { video_ids: ids });
    } catch (e) {
      error = e.message;
    }
  }
</script>

{#if mine.length}
  <div class="waiting">
    <span class="muted">
      {mine.length === 1 ? 'The video waits' : `${mine.length} videos wait`} for the AV1 encode; until then it plays only where the browser can.
      <a href={links.queue()}>Encode queue</a>
    </span>
    {#if first}
      <span class="muted">Next in the queue.</span>
    {:else}
      <button class="btn" onclick={next}>Encode next</button>
    {/if}
    {#if error}<span class="error" role="alert">{error}</span>{/if}
  </div>
{/if}

<style>
  .waiting { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 16px; padding: 12px 16px; border: 1px solid var(--border); border-radius: 12px; font-size: 14px; }
  .waiting a { text-decoration: underline; }
</style>
